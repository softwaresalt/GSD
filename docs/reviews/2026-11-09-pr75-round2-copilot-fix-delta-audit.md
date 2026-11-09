---
title: "PR 75 Copilot review round 2 fix delta audit"
description: "Records the bounded delta re-audit for the PR 75 Copilot review round 2 fixes across U2, U3, U4, U5, U6, U7, U8, U9a, U10a, and U10b."
doc_type: review
source: docs/reviews/2026-11-09-pr75-round2-copilot-fix-delta-audit.md
date: 2026-11-09
shipment_id: "236-S"
feature_id: "229-F"
plan_revision: 1
audit_outcome: AUDIT_FINDINGS_RESOLVED
observed_parent_commit: "d14be1e8a658e7a9d9e2481ec74e9b191caab7c6"
observed_candidate_tree: "ae6774184dd05e24d71150f7be656490b7b3865b"
---

# PR 75 Copilot Review Round 2 Fix Delta Audit

## Observed Delta Scope

This bounded delta re-audit covers the fourteen artifacts modified in response
to GitHub Copilot review `5831224999` on PR #75 (parent commit
`d14be1e8a658e7a9d9e2481ec74e9b191caab7c6`, pre-audit candidate tree
`ae6774184dd05e24d71150f7be656490b7b3865b`).

## Resolved Findings & Ten-Category Delta Verification

1. **Inline Thread `4516845008` (`229.003-T.md` / `U3`)**: Clarified that
   `CASWriteWithBackoff` guarantees serializability across cooperating writers
   (that honor `<dir>/.<base>.lock`), that `Check 2` narrows—but cannot
   eliminate—the pre-rename race window against an uncooperative external
   writer, and that `U1` path-intersection ownership (`FOREIGN_FILE_OVERLAP`)
   and explicit operator quiescence remain required where uncooperative writes
   on touched paths must be preserved.
2. **Inline Thread `4516845078` (`229.004-T.md` / `U4` & `U3`)**: Moved
   `internal/ops/atomicwrite.go` into `U3` (`229.003-T.md`, 3 files in
   `internal/ops/`) and added `internal/gates/core.go` to `U4` (`229.004-T.md`,
   3 files in `internal/gates/`) to wire `ValidateNonVacuousTestRun` into
   `RunGateCheck` (`internal/gates/core.go:546`) with a gate-level zero-exit
   `[no tests to run]` rejection test.
3. **Inline Thread `4516845127` (`229.006-T.md` / `U6`)**: Required
   phase-specific terminal completion evidence for archived `shipped` shipments
   (requiring committed `docs/closure/<shipment_id>-*-post-merge-closure.md` on
   `origin/<baseRefName>` with `closure_status` in `{"READY",
   "READY_WITH_CONDITIONS"}` and `compaction_status` in `{"done",
   "degraded"}`), keeping interrupted post-archive closure checkpoints `active`.
4. **Inline Thread `4516845172` (`229.011-T.md`, `229.008-T.md`, `229.012-T.md`
   / `RSR-2`)**: Required pre/post raw-byte SHA-256, mode (`IndexMode` and
   working-tree file mode), and existence comparisons on all non-target dirty
   paths across `git commit` to detect pre-commit hook mutations.
5. **Review-Body Finding 1 (`229.002-T.md:32` / `U2`)**: Added `internal/cli/cli.go`
   to `229.002-T.md` (3 files, depending on `229.001-T`, with `229.007-T`
   depending on `229.001-T` and `229.002-T`) to expose the CLI adapter `gsd gate
   leaf-diff --capture <file>` and `--verify <file> --allowed-paths <csv>`.
6. **Review-Body Finding 2 (`229.002-T.md:35` / `U2`)**: Switched `U2` leaf
   snapshots to compare raw-byte digests (`WorktreeRawSHA256`, `IndexRawSHA256`),
   `IndexMode`, working-tree `FileMode`, `Size`, and `Exists`, covering
   newline-only (`CRLF -> LF`) and mode-only (`0644 -> 0755`) mutations.
7. **Review-Body Finding 3 (`229.006-T.md:40` / `U6`)**: Required
   `backlogroot.Resolve(workspace, nil)` (`internal/checkpoint/scan.go:120`) for
   archive lookup with `.backlog` and `BACKLOGIT_WORKSPACE_DIR` test fixtures.
8. **Review-Body Finding 4 (`229.006-T.md:41` / `U6`)**: Required the portable
   checkpoint delegate executable-resolution and fixed-argument pattern from
   `internal/checkpoint/create.go:49-62` instead of hardcoding
   `.\.bin\backlogit.exe`.
9. **Review-Body Finding 5 (`229.009-T.md:38` & `229.005-T.md` / `U5` & `U9a`)**:
   Aligned `ValidatePlanReviewPassBudget` and `plan-review` to record `verdict:
   "PASS"` with deferred advisory follow-ups noted when `P0 == 0 && P1 == 0`,
   satisfying `EvaluateHarvestAdmission` (`internal/ops/reviewvalidate.go:216-236`).

All ten categories in `.github/instructions/shipment-documentation-audit.instructions.md`
pass (`AUDIT_FINDINGS_RESOLVED`).
