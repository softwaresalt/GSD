---
title: "Compacted 246-S / 239-F post-merge closure memory"
doc_type: memory
date: "2026-11-22"
shipment_id: "246-S"
feature_id: "239-F"
status: complete
observed_revision: "982dd209bfe01a38e9d57eb784ca111343bba839"
---

# 246-S / 239-F Compacted Post-Merge Memory

## Outcome

- Feature PR `#114` merged to `main` as the two-parent merge commit
  `982dd209bfe01a38e9d57eb784ca111343bba839`; the final reviewed feature
  HEAD was `c2d2faa531004092dbfdad8768b88abaeec38f6f`.
- Local readiness was `READY_WITH_FOLLOWUPS` with `P0=0` and `P1=0`.
  Three actionable Copilot findings—Windows root-junction pinning,
  case-insensitive `.git` exclusion, and ceiling-separator handling—were
  fixed, replied to, and dispositioned. Linux CI, native Windows targeted
  tests, the CLI/runtime smoke, markdownlint, topology, and P-018 checks
  passed.
- The first close attempt stopped safely on stale evidence for `239.010-T`.
  After explicit operator approval, `repair-evidence` moved that record from
  divergent HEAD `42ffdb6c` to the merged implementation commit `dee6bb2e`.
- A fresh Pre-Mode report returned `PROCEED`, Step 0(d) selected `CASCADE`,
  and mutating close completed in 341 seconds with exit code 0,
  `mutation_state: completed`, and `postcondition_verdict: pass`.
  Post-Mode returned `PROCEED`, and linked-deliberation disposition was
  complete with an empty set. The shipment, feature, and all 12 tasks are
  archived exactly once.

## Evidence and Decisions

- Final close evidence:
  [246-S-239-F-close-evidence.json](../../closure/evidence/246-S-239-F-close-evidence.json)
- Superseded failed-close evidence:
  [246-S-239-F-close-evidence.superseded-085b025b7e4bf9a92ac853ded28386b5.json](../../closure/evidence/246-S-239-F-close-evidence.superseded-085b025b7e4bf9a92ac853ded28386b5.json)
- Runtime verification:
  [2026-11-22-246-s-runtime-verification.md](../../closure/2026-11-22-246-s-runtime-verification.md)
- Backlog reconciliation evidence remains under `.backlogit/reconcile/` and
  is not part of this documentation compaction.
- Active P-021/source follow-ups `266FA048`, `0E1BD25A`, `DFAE249E`,
  `F4CA2DB7`, `ED58AA34`, `D7AB45CF`, `E17152B7`, `F77640A3`,
  `A4896BA1`, `D77D4B00`, `9916EA4C`, `82469288`, `657E396F`, `EF9402A4`,
  `B2E20BBF`, `2BF2ABC0`, `03ADCC69`, `F4078D0A`, `CF41AB28`, and
  `5D787D70`, plus operator intake `1BA1B6E2`, remain preserved.
- Feature `239-F` had no source stash or source deliberation ID; no
  independent source-archive operation was appropriate.

## Closure Boundary

P-020 Tier-1 consolidation is complete for the just-closed memory. Active
checkpoints and the fresh runtime-verification record were preserved. The
canonical post-merge closure artifact was not yet created at the compaction
capture boundary and was deliberately outside that pass. It was created later
on the same closure candidate as
`docs/closure/246-S-239-F-post-merge-closure.md`.

## Archived Original

- [246-s-post-merge-closure-memory.md](../../archive/memory/246-s-post-merge-closure-memory.md)
