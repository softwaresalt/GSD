---
title: "Hermetic Git binding fixtures: Stage handoff"
description: "Concrete 260-S handoff for one fresh supervised Ship session."
doc_type: memory
date: "2026-12-21"
created_at: "2026-12-21T01:03:34Z"
agent: stage
source_stash_id: "6077299B"
source_deliberation_id: "048-DL"
feature_id: "252-F"
task_ids:
  - "252.001-T"
shipment_id: "260-S"
selected_branch: feat/hermetic-git-binding-fixtures
handoff_status: ready
completed_at: "2026-12-21T01:08:47Z"
completion_checkpoint: .backlogit/checkpoints/checkpoint-20261221-010846.json
---

# Hermetic Git Binding Fixtures: Stage Handoff

## Persistent Execution Contract

Shipment `260-S` contains exactly `252-F`, then `252.001-T`, both queued.
The one task is S / medium, estimated at 90-120 minutes. Size provenance is
`agent` / `ah-stage-sizing-v1`; complexity was written separately. Its only
harness declaration is `harness-surface:harness-architect`; no route label
was assigned by Stage.

The semantic branch is `feat/hermetic-git-binding-fixtures`, bound through the
workspace-local GSD command in `.gsd/gates/shipment-branch/260-S.branch`.
For another checkout, reproduce that agreeing binding through the command;
never edit Backlogit or rebind to another branch.

| Artifact | Path |
| --- | --- |
| Decision | `docs/decisions/2026-12-21-hermetic-git-binding-fixtures-deliberation.md` |
| Plan revision 2 | `docs/plans/2026-12-21-hermetic-git-binding-fixtures-plan.md` |
| Review authority | `docs/reviews/hermetic-git-binding-fixtures-plan-review.md` |

The scope review at revision 1 is followed by one concrete metadata delta at
revision 2, both PASS with no open P0/P1. Every selected persona is covered
inline, with `single-agent-declared-degradation`; no independent or
cross-model review is claimed. The graph digest is
`765bf52c532c0616c88ca2178f9aa4812752afa8dccc2fc07d37ae1b0340f4b6`.

## Selected Change and Protected Scope

Keep the canonical runner's contained TEMP/TMP/TMPDIR/GOTMPDIR behavior.
Isolate deliberately no-repository fixtures at a private per-call candidate
probe seam, retaining real Git failures and the exported wrapper's original
ancestor discovery. Protect ignore-before-write, error identity/diagnostics,
no publication on error, containment and idempotence.

The accepted Ship File Budget is an exclusive bullet list containing
`internal/gates/branch_binding.go` and `internal/gates/branch_binding_test.go`.
The latter is the exact-stem paired test. No runner, shared sanitizer,
configuration, schema, template or new dependency is budgeted.

Related `7E21051A`, `33FF1749`, `21CEFF44` and every other follow-up remain
unselected. Seven-day spike retention is not runtime-temp policy.
The hosted-CI P-014 waiver for `259-S` does not carry forward.

## Admission Evidence and Sequencing

Assembly/review authority commit:
`7f09f7eeb737fde5412cd2bf703b4a37152ace0a`.
This preserves the reviewed graph on the selected implementation branch.
It is not represented as an upstream-main cadence approval.

Native Stage verification passed frontmatter/Markdown, render-self drift,
actual DAG readiness, shipment readiness and one-task plan cadence. Native
topology passed every check with explicit branch binding, committed shipment
manifest, predecessor readiness, single-worktree and foreign-file exclusion.
Harness resolution is `HARNESS_READY` / `ALL_SURFACES_PRESENT`.
Size composition read-back is integer `unsized: 0`, mapping histogram `S: 1`.

The explicit completed origin predecessor is `259-S`. Its transitive chain
is `259-S -> 255-S -> 254-S -> 253-S`, each archived as shipped; every
READY_WITH_CONDITIONS closure in this chain has its conditions satisfied.
There is no open-condition item edge and no `dag-root` bypass.

Initial assembly preflight exposed missing sequencing and an uncommitted
manifest; both were corrected before final topology. The applicable native
Stage cadence check is `plan-simulation / pre_approval`, and it passed with
one real harvested task and the revision-2 digest above. Separate concrete
read-back verified exact plan/task IDs, no task dependencies, wave 1,
`per_task_full`, parent membership, size/complexity and the two-path File Budget.

Two additional, out-of-phase standalone `pre_claim` cadence diagnostics were
refused: candidate HEAD cannot be its own trusted base, and the local
assembly commit is not an ancestor of `refs/remotes/origin/main`.
The native trust check deliberately requires upstream ancestry and retrieves
the plan/review from that upstream commit. No upstream approval is claimed,
no ref or trust configuration was changed, and this mode was not rerun.
It is not a Stage assembly requirement: Stage Step 5 uses the pre-approval
simulation; current Ship startup uses its topology/lease/baseline/claim path.
Fresh Ship must still apply every applicable admission at its correct phase.

Only source stash `6077299B` was archived after verified assembly, with its
original evidence retained and forward references to `048-DL`, `252-F`,
`252.001-T`, `260-S`, decision, plan, review, branch and assembly commit.
Every other active stash record remained byte-for-byte unchanged.

The guarded adapter created V1 Stage completion checkpoint
`.backlogit/checkpoints/checkpoint-20261221-010846.json`, with all domain data
under `context` and a specific no-Stage-re-entry resume hint. It was resolved
through Backlogit and read back as terminal `resolved`; the older foreign
checkpoint was not touched.

## Workspace and Tooling

The starting checkout was `main` at `797b9a216774ba38bb9c11a0b157d8c15b28e504`.
Other GSD sessions were idle before branch preparation. The historical
`257-S` lease names PID 40988, which was not running; neither lease nor
unrelated session state was modified.

Three pre-existing untracked foreign files remain untouched: the resolved
December-20 intake checkpoint, `.github/github-app.yml`, and the December-20
intake continuity memo. Their raw SHA-256 values, existence and modes were
checked around Stage commits. They must not be staged by Ship as its work.

Engram CLI workspace binding failed to reach Ready; narrow known-path code,
closure and compound reads supplied declared degraded retrieval. KBDB is
disabled. The installed impl-plan and plan-harden protocols were read directly;
the skill dispatcher lacks impl-plan. Runtime Auto routing cannot attest the
configured Stage route. These degradations remain disclosed, not gate waivers.

The new feature's missing terminal LF was corrected through a description-only
Backlogit update. This is scoped artifact hygiene, not the deferred writer
migration. Stage made no source/test/config edits and ran no build, test suite
or linter. No automated Stage-to-Ship pipeline, shipment claim/close, push,
PR creation or merge occurred.

## Fresh Ship Session

Stage is complete; no Stage re-entry is required. Acquire one fresh Ship lease
for `260-S` on the selected branch. Generate a compiling assertion-RED harness, then implement
and prove GREEN using the real nested Git fixtures and contained temp.
Complete canonical Windows/local verification and hosted Linux CI without
an inherited waiver or correctness-by-retry.

Use combined mode: one Draft PR, in-branch closure, `gh pr ready`, and one
P-009 merge commit under applicable operator authority. Preserve the plan's
rollback and failure-disposition requirements. Stage stops at this handoff.
