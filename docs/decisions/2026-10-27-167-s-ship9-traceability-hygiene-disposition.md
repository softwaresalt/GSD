---
title: "167-S SHIP-9 Traceability Hygiene Disposition"
description: "Evidence-backed dispositions for 159.001-T (34D50F2D archival) and 159.003-T (P-020 Phase 2 re-assessment and record-only checkpoint tracking decision)"
doc_type: decision
date: 2026-10-27
status: decided
shipment: 167-S
feature: 159-F
tasks:
  - 159.001-T
  - 159.003-T
agent: ship
---

# 167-S SHIP-9 Traceability Hygiene Disposition

This record captures the dispositions required by tasks `159.001-T` and `159.003-T` of
shipment `167-S` (feature `159-F`). All measurements were taken on branch
`feat/167-s-backlog-docs-traceability-hygiene` after the Go-port commit `208400a`
("feat: complete Go port, .gsd rebrand, history cleanup, and two-file zip bundle install").
Historical statements below are observations at that point, not claims about later states.

## Decision 1 - Stash entry 34D50F2D archival (159.001-T)

**Disposition: ARCHIVAL STANDS. No stash entry was mutated.**

### Investigate-first evidence (recorded before any stash mutation)

| Evidence item | Observation |
|---|---|
| Candidate (c) "a background Verification & Compaction layer" | Still explicitly DEFERRED, tracked as "living tracker 34D50F2D", in `docs/design-docs/crash-resumption-prune-on-restore-protocol.md` (section "Deferred (living tracker 34D50F2D)"), `.github/agents/_orchestrator.agent.md` and `templates/agents/_orchestrator.agent.md.tmpl` |
| Archived `34D50F2D` payload | Absent. `.backlogit/archive/stash.jsonl` holds 4 entries at this tree, none with this ID; the Go-port commit `208400a` pruned the pre-Go-port archive |
| Active stash | No entry with ID `34D50F2D` |
| `docs/archive/deprecated-supervisor-design/` | Not present in the tree (removed by `208400a`) |

The task charter binds a fail-safe rule: if the evidence is ambiguous, record the ambiguity and
leave the archival standing; no stash entry is mutated until the evidence is recorded and the
decision is written down. The ambiguity here is not whether candidate (c) is still deferred (it
is, on three live references) but whether the entry can be reactivated faithfully: the payload
of `34D50F2D` is absent from both the active and the archived stash, so its text cannot be
recovered from the tree, and reactivating it would require reconstructing the text from memory,
which is fabrication. The fail-safe direction therefore applies. Observed state: `34D50F2D` is
not present in the active or archived stash at this tree, so it is a tracker name whose
payload is unresolvable, not an entry this shipment can show was archived on a given date; the
archival is left as found. The original concern that an archive may have been premature is left
unresolved, and the durable design-doc tracker below is the mitigation.

### Part B disposition (repointing three dangling references)

**Not applicable.** The repointing duty in `159.001-T` applies only if the entry is reactivated,
and it is not. Its target `docs/archive/deprecated-supervisor-design/` is absent. No reference
was repointed.

### Consequences

* No stash mutation, no repointing.
* References to `34D50F2D` in the design doc, the dogfood Orchestrator agent and the
  Orchestrator template (the three locations named by the task) are unchanged. Other mentions
  exist in planning and decision records (`docs/plans/`, `docs/decisions/`) and
  `.backlogit/memories.json` as historical context. The design doc is inside `docs/**` but is
  not edited because there is no new target ID to repoint to; the agent and template are
  outside this shipment's `docs/**` and `.backlogit/**` blast radius.
* `docs/design-docs/crash-resumption-prune-on-restore-protocol.md` continues to serve as the
  durable tracker for deferred candidate (c).

## Decision 1b - Shipment dependency repoint (167-S)

`167-S` previously depended on `168-S`, which no longer exists in `.backlogit/queue/` or
`.backlogit/archive/`. The operator authorized repointing `dependencies` to `183-S`, giving the
chain `182-S` then `183-S` then `167-S`. `183-S` is shipped and archived. This is a P-011
carry-forward backlog change committed before the claim; it is a recorded deviation from the
plan, which predates the retirement of `168-S`.

## Decision 2 - P-020 Phase 2 re-assessment (159.003-T Part A)

**Disposition: the four named candidates no longer exist; nothing to consolidate; one P-021 capture.**

The four named candidates were checked on the branch tree:

| Named candidate | Present on tree |
|---|---|
| `docs/plans/2026-08-20-docline-lint-restoration-plan.md` | No (retired by `208400a`) |
| `docs/plans/2026-08-20-ship-stash-archive-operation-migration-plan.md` | No (retired by `208400a`) |
| `docs/plans/2026-08-20-template-dogfood-paired-edit-contract-plan.md` | No (retired by `208400a`) |
| `docs/memory/098-S-closure.md` | No (retired by `208400a`) |

Measured per-directory recursive counts, taken before the `167-S` artifacts were added
(compact-context defaults `max_files` 40, `max_size_kb` 500). This is the canonical table;
other `167-S` records cite it. Sizes are working-tree bytes (CRLF line endings on this
checkout); committed-blob sizes are about 1735.5 KB, 27.9 KB and 286.2 KB for plans, memory and
closure respectively, and no trigger conclusion differs between the two methods.

| Directory | Files (recursive) | Size KB (recursive) | Files trigger | Size trigger |
|---|---|---|---|---|
| `docs/plans/` | 38 | 1758.7 | not exceeded | exceeded |
| `docs/memory/` | 13 | 28.2 | not exceeded | not exceeded |
| `docs/closure/` | 28 | 293.1 | not exceeded | not exceeded |

`docs/plans/` exceeds the size trigger and 18 plans carry an appended `## Plan Review` section.
The task's scope bound is exactly the four named candidates and states that a further candidate
revealed by re-assessment is a P-021 capture. That capture was recorded as stash entry
`BAEB8393` (`DEFERRED SCOPE EXPANSION`). No consolidation was performed and no content was
deleted. The space-hash truncation guard was run over all artifacts produced by `167-S`; see the
audit record `docs/reviews/2026-10-27-167-s-documentation-audit-record.md`.

## Decision 3 - Checkpoint tracking (159.003-T Part B, RECORD-ONLY)

**Decision: KEEP CHECKPOINTS TRACKED, ADD NO IGNORE RULE, CHANGE NOTHING IN THE GIT INDEX.**

Corrected premise, measured on this branch:

* `.gitignore` carries no `.backlogit/checkpoints/` rule. `git check-ignore -v` on a checkpoint
  file exits 1 (not ignored).
* `.backlogit/checkpoints/` files are tracked. At measurement time `git ls-files
  .backlogit/checkpoints` returned 4 files (the plan recorded 19 at an earlier HEAD; the count
  differs because the Go-port history cleanup reduced the tracked set).
* They are load-bearing P-017 and crash-resumption audit evidence; nothing is inconsistent.
* `git rm --cached` is a destructive index mutation. It was not run, and it is not
  pre-authorized: merge approval never implies destructive-command authority. Any future
  untracking requires a distinct explicit operator approval naming the exact paths, obtained at
  execution time. Under dark-factory mode it never runs.

Verification: `git diff --stat -- .gitignore` is empty and no index entry under
`.backlogit/checkpoints/` changed.

## Deferred follow-ups

* `BAEB8393` - docs/plans Phase 2 consolidation (P-021 capture from Decision 2).
* `495204ED` - Go verifier for the per-directory recursive P-020 property (P-021 capture from
  `159.002-T`; see `docs/closure/2026-10-27-167-s-pr411-p020-forward-correction.md`).
