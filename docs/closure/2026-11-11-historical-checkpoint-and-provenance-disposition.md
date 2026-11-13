---
title: "Historical 237-S checkpoint and provenance disposition"
doc_type: provenance
date: "2026-11-11"
shipment_id: "238-S"
feature_id: "231-F"
---

# Historical 237-S Checkpoint and Provenance Disposition

## Checkpoint Evidence

The resolved checkpoint `.backlogit/checkpoints/checkpoint-20261111-045849.json`
records a pre-U4 partial safe-close, not a completed closure. Its
`closure_state` expressly forbade committing that partial state. The two
early reconciliation reports were local-only evidence of that attempt;
neither is present in `main` or the current worktree. Their absence does
not erase the checkpoint's historical account or imply they were published.

| Checkpoint `context.evidence` path | Provenance and disposition |
|---|---|
| `.backlogit/reconcile/237-S-pre-20261111T045617Z.md` | Local-only pre-U4 partial safe-close report. The later committed pre-close report is `.backlogit/reconcile/237-S-pre-20261111T081600Z.md`. |
| `.backlogit/reconcile/237-S-safe-close-20261111T045617Z.md` | Local-only pre-U4 partial safe-close report. The later cascade disposition and post-close evidence are listed below; they do not retroactively make the partial attempt successful. |
| `docs/closure/evidence/237-S-230-F-close-evidence.json` | The path on `main` contains the later post-U4 cascade close evidence, rather than proof that the earlier partial safe-close completed. |
| `docs/closure/2026-11-11-237-s-runtime-verification.md` | The historical runtime report is committed on `main`; the later U4 runtime report and closure record provide subsequent context. |

The post-U4 record on `main` also includes:

- `.backlogit/reconcile/237-S-disposition-halt-20261111T081904Z.md`
- `.backlogit/reconcile/237-S-disposition-20261111T082200Z.md`
- `.backlogit/reconcile/237-S-post-20261111T082200Z.md`
- `docs/closure/2026-11-11-237-s-u4-runtime-verification.md`
- `docs/closure/237-S-230-F-post-merge-closure.md`

The closure record describes the later authorized cascade, the retained
halt report and lock-custody deviation, `DISPOSITION_COMPLETE`, and
post-mode `PROCEED`. It does not convert the earlier partial safe-close
into a completed operation.

## Stage Reconciliations

| Source | Disposition and resolving paths |
|---|---|
| `399B5BEE` | The checkpoint evidence and later replacements are mapped above. |
| `264A3836` | `docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md` enumerates the five harvested sources: `4FAFFB1E`, `56C42010`, `4F7B8BA7`, `21B5E77E`, and `8C075348`. |
| `28320D0E` | The plan, `docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md`, `docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md`, and `docs/memory/2026-11-11/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md` reconcile the final U4 disposition: 1.13 is YAML-enabled; compiled defaults remain 1.11/1.12, with 1.10 where behavior-specific. |
| `45CCBF59` | `docs/reviews/2026-09-27-agent-skill-frontmatter-conformity-plan-review.md` is Stage's explicit historical provenance reconstruction and disposition. |

## Invariance Evidence

The checkpoint was not edited; its working-tree SHA-256 invariance check
is recorded in the task's verification evidence. At observed revision
`41f015815e68c920b5fe171ea80de1014a283612`, the checkpoint blob's SHA-256
is `d946ff39cdb9d0982d3f4321a6762c5e5ad35086267f38501cf1426a9e134b19`.
At that same observed revision, the archived Stage memory's blob is
byte-identical to the source blob before compaction commit `f834ca75`,
both SHA-256
`ee6f850d6d4156e952709213eca3f296c941e0d543f7b476289bb70641a1bd75`.
Its existing Windows checkout uses CRLF bytes; the worktree file was
preserved unchanged, and its LF-normalized content matches that blob.
