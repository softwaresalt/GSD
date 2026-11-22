---
title: "Decided plan: 246-S stabilization and startup-temp containment"
doc_type: decided-plan
status: shipped
date: "2026-11-22"
feature_id: "239-F"
shipment_id: "246-S"
tasks:
  - "239.001-T"
  - "239.002-T"
  - "239.003-T"
  - "239.004-T"
  - "239.005-T"
  - "239.006-T"
  - "239.007-T"
  - "239.008-T"
  - "239.009-T"
  - "239.010-T"
  - "239.011-T"
  - "239.012-T"
plan_review_verdict: PASS
pr: 114
merge_commit: "982dd209bfe01a38e9d57eb784ca111343bba839"
supersedes: "docs/archive/plans/2026-11-20-wave1-246s-stabilization-and-startup-temp-plan.md"
---

# Decided Plan: 246-S Stabilization and Startup-Temp Containment

This record consolidates the approved, hardened, two-cycle plan for Feature
`239-F` / Shipment `246-S`. The plan-review verdict was `PASS`, with zero open
P0/P1/P2/P3 findings in the final delta. The verbose original is
[archived here](../archive/plans/2026-11-20-wave1-246s-stabilization-and-startup-temp-plan.md);
the review record remains
[here](../reviews/2026-11-20-wave1-246s-stabilization-and-startup-temp-plan-review.md).

## Final Decisions

1. Preserve width isolation: twelve tasks, at most three owned files per
   task, 27 unique files, and zero inter-task or foreign-file overlap.
2. Treat concurrency, OS-handle lifecycle, and path containment as protected
   invariants. Synchronize `boundedBuffer` without lock inversion or aliased
   return storage; pin and atomically publish review-lock leaves; fail closed on
   moved, swapped, symlinked, or non-regular objects; and recover
   same-process double-failure abandonment without weakening release semantics.
3. Make release conversion verification authoritative: validate SemVer and
   `SHA256SUMS` strictly, stage outside `.autoharness` and `.gsd`, keep verified
   executable and bundle handles open through launch and copy, and require
   host-appropriate assets.
4. Keep skill-reference and line-ending verification non-blocking and
   workspace-contained, delegating regular-file inspection to
   `ops.ReadContainedReviewFile`, preserving errors with `errors.Is`, and
   cancelling workers on context completion.
5. Keep temp and Git-ceiling paths inside the workspace on POSIX and Windows.
   Verify every ancestor, support trusted macOS `/private` aliases and MSYS2
   paths, and create each directory segment without following a relocated
   intermediate.
6. Align the hardened plan template and installed mirror, then refresh the
   harness-manifest checksums only after dependent units complete.
7. Use a candidate-overlay snapshot for full verification so dirty foreign
   `.gsd/carry-forward.yaml`, `.mcp.json`, and `references/*` state cannot be
   captured or reverted by this shipment.

## Completed Implementation Units

| Unit | Final scope |
|---|---|
| `239.001-T` | Synchronize `boundedBuffer` writes/copies and defensive reads in `internal/ops/exec.go`. |
| `239.002-T` | Harden `convert-to-gsd.ps1` release selection, `SHA256SUMS`, staging, hash verification, and pinned-handle launch. |
| `239.003-T` | Replace unsafe skill-reference traversal with contained, non-blocking reads and `os.OpenRoot`. |
| `239.004-T` | Make review-lock release idempotent and handle-anchored across Windows and Unix. |
| `239.005-T` | Publish shared lock metadata by rooted temp-file and hard-link CAS, with rollback and double-failure recovery. |
| `239.006-T` | Consolidate non-vacuous verification validation in `internal/ops/verifyrunner.go`. |
| `239.007-T` | Add line-ending worker cancellation and delegate non-vacuous validation to `internal/ops`. |
| `239.008-T` | Contain startup-template temp and Git-ceiling paths, including trusted macOS aliases. |
| `239.009-T` | Document and render `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` defaults. |
| `239.010-T` | Apply contained stepwise temp rerouting to live PowerShell and POSIX startup scripts. |
| `239.011-T` | Align `plan-harden` strict-safety contracts and refresh manifest checksums. |
| `239.012-T` | Add Windows ACL and post-close lock replacement regressions. |

## Verification and Closure

- Native Windows targeted lock/startup tests passed, as did cross-platform
  Linux and Darwin build/vet checks for the lock surfaces.
- Candidate-snapshot build, CLI help, line-ending gate, workspace verification,
  and pre-review gates passed. Linux CI supplied the green full cross-platform
  record.
- Feature PR `#114` merged as
  `982dd209bfe01a38e9d57eb784ca111343bba839`.
- Shipment close completed with `PROCEED`, `CASCADE`, exit 0, and
  `postcondition_verdict: pass`.
- Rollback remains a merge revert plus redeployment of the prior release
  artifact when CLI build/help, startup containment, lock integrity, or
  manifest verification regresses.

## Preserved Boundaries and Follow-Ups

Foreign `.gsd/carry-forward.yaml`, `.mcp.json`, `.gsd/staging`, and
`references/*` state was not owned by this plan. Active P-021 follow-ups and
operator intakes remain outside the completed shipment for later Stage
deliberation; they were not silently absorbed into 246-S.
