---
title: "PR 74 round-two preservation delta audit"
description: "Records native Git observations and the reviewed second hosted-fix batch."
doc_type: review
source: docs/reviews/2026-11-07-pr74-round2-preservation-delta-audit.md
date: 2026-11-07
plan_revision: 26
review_attempt: 21
shipment_id: "235-S"
audit_outcome: AUDIT_FINDINGS_RESOLVED
observed_parent_commit: "2f545fd31c4d396208fc39f544b395a49b9cdc37"
observed_candidate_tree: "c62bf7b4c24378b7bafa9cba4b03ad5caa5ec0c2"
---

# PR 74 Round-Two Preservation Delta Audit

## Findings and Review

The named 16-file candidate addresses review `5814990137`; this record was
added afterward and does not identify its own containing commit.

| Comment | Reviewed correction |
|---|---|
| `4503723771` | Record pending intent before each mutation; reconcile pending and completed operations against saved preimages and actual state. Preserve child-repository commit pins and original symbolic HEAD state. |
| `4503723795` | Active or uncertain execution uses a non-mutating raw/index snapshot, not a cleaning stash. Re-read lifecycle and content after capture; preserve active claims, checkpoints and the execution baseline. |
| `4503723820` | Record working-tree and index presence independently. Missing files have explicit absence records. For a verified complete pending inventory, use a literal directory stash instead of an unsupported staged-deleted leaf pathspec. |

Review attempt 20 covers revision 25; attempt 21 covers the additional
working-ignore-rule preservation in revision 26. Three-provider review and
independent rubber-duck review found no functional blocker in this scope.
All seven backlog summaries select revision 26 / attempt 21. The memory
recording timestamp was corrected to `2026-11-07T22:02:43Z`, after its observations.

## Native Observations

Private fixtures were run under an ignored local directory and independently
reviewed. Their files are not publication dependencies or included in this PR.

- Ordinary cleaning stash reset uncommitted active claim/task files and removed
  an untracked recovery file. Non-mutating raw/index capture left those files,
  statuses and index state unchanged.
- An exact staged-deleted leaf pathspec failed with native exit 128 without
  changing state. In a complete, quiescent pending-work fixture,
  `git --literal-pathspecs stash push --include-untracked -- .` exited 0,
  left status and both diff checks clean, and exact-OID `apply --index`
  restored staged/unstaged deletions, index semantics and raw CRLF bytes.
  Ignored fake cache files were absent from every stash tree.
- A mock intent recorded before baseline removal allowed exact byte restoration
  after interruption before completion recording. Unperformed intent was a
  no-op; unexpected replacement content was rejected without overwrite.
- Clean child-repository fixtures restored attached and detached HEAD state.
  An advanced original branch was rejected without checkout or overwrite;
  child-local commit pins remained reachable.
- A working-only ignore-rule control exposed retained caches after stash.
  The owned temporary exclude suffix kept the original pending inventory
  unchanged, allowed a clean stash state, and was removed only after exact
  original ignore rules and exclude bytes were restored.

These are native Git and mock-recovery observations, not proof that production
Go code, concurrent execution or power-loss durability is implemented.
Child-repository tests require clean internal working trees.

## Evidence Identities and Boundaries

Generated local observation records were hashed:

| Observation | SHA-256 |
|---|---|
| Complete-directory stash | `b9ee25c8abdec5c960a59002b0d372fe9747366ba3389a2746703e497f7c1d1e` |
| Child HEAD restoration | `22165f86a39f889a48031b382c08a5d59c85d8016aa310f13d26749d36913fdc` |
| Working ignore rules | `6da8725f56e3fb0aca2019958d9152acb31e93e4134f8b60f76d55b3c2a74036` |

Prior review records and audits are immutable historical observations, not
current-HEAD readiness. The PR body owns that readiness. No actual preservation,
shipment claim, baseline detachment, or runtime implementation occurred in
this fix batch. The original protection snapshot remains unchanged.
