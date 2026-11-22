---
title: "246-S / 239-F post-merge operational closure"
doc_type: closure
date: "2026-11-22"
shipment_id: "246-S"
feature_id: "239-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "982dd209bfe01a38e9d57eb784ca111343bba839"
last_code_affecting_head: "c2d2faa531004092dbfdad8768b88abaeec38f6f"
feature_pr: 114
close_path: "cascade"
close_evidence: "docs/closure/evidence/246-S-239-F-close-evidence.json"
conditions: []
---

# 246-S / 239-F Post-Merge Closure

## Summary

- Feature PR `#114` merged as the two-parent merge commit
  `982dd209bfe01a38e9d57eb784ca111343bba839`. The final reviewed and
  code-affecting feature HEAD was
  `c2d2faa531004092dbfdad8768b88abaeec38f6f`.
- Shipment `246-S` delivered Wave 1 Track A for Feature `239-F`: bounded
  process output, release migration containment, skill-reference containment,
  cross-platform review and CAS lock publication, cancellation-aware line-ending
  preflight, in-workspace startup temp routing, strict plan hardening, and
  manifest checksum synchronization.
- PR `#114` local readiness was `READY_WITH_FOLLOWUPS` with `P0=0` and `P1=0`.
  Runtime verification was `PASS_WITH_FOLLOW_UP`.

These are immutable observations. Current-HEAD readiness for the closure PR is
carried by that PR's mutable body, not by this artifact.

## Closure Execution

The first closure classify selected `CASCADE` with backlogit `1.13.0` engine
semantics verified. Its mutating attempt performed no mutation because
`239.010-T` completion-gate evidence was stale from divergent HEAD
`42ffdb6cfde34dcbbbdea00d52f827264daced0e`. The operator explicitly approved
the `repair-evidence` break-glass path. `backlogit` repaired `239.010-T` against
implementation commit `dee6bb2e5985e72c2dd2fdffe608f42a1eeede68`, verified as
part of merged PR `#114`.

The pre-authorization context in `checkpoint-20261122-051232.json` is a
historical halt snapshot: it correctly records `action_result: blocked` and
`approval_required: true`. In the resumption turn timestamped
`2026-11-22T05:17:50.296Z`, the operator explicitly selected that checkpoint,
authorized the operator-only `239.010-T` evidence repair, and approved the
mutating cascade close. The repair command completed at
`2026-11-22T05:18:25.962Z`; checkpoint
`checkpoint-20261122-051232.json` resolved at
`2026-11-22T05:19:02Z`. The stale blocked fields therefore describe the
historical halt that preceded the operator's later authorization, not the
closure's final state.
The independent disposition is recorded in
`docs/closure/evidence/246-S-239-F-operator-approval.json`.

The failed post-close record was preserved byte-exact as
`docs/closure/evidence/246-S-239-F-close-evidence.superseded-085b025b7e4bf9a92ac853ded28386b5.json`.
Its preserved SHA-256 is
`9e39a51c66090aa73ec30ab70a3fabfc101a0b27dd46738bfd8885362f3cf4fe`.
The closure retry refreshed `--classify-only --replace-pre-close`, wrote fresh
pre-close evidence, and Step 0(d) recorded `agreed` for `CASCADE` and qualifying
feature `239-F`.

The approved attached cascade close ran from `2026-11-22T05:21:30Z` to
`2026-11-22T05:27:12Z` and completed with exit code `0`,
`mutation_state: completed`, and `postcondition_verdict: pass`. Run ID:
`d82b6bf01e1503abb4a5fe138b620eb9`.

- Pre-mode: `.backlogit/reconcile/246-S-pre-20261122T052042Z.md`, `PROCEED`.
- Post-mode: `.backlogit/reconcile/246-S-post-20261122T052749Z.md`, `PROCEED`.
- Linked-deliberation disposition: `DISPOSITION_COMPLETE`, empty disposition
  set, zero unresolved references, zero durable advisories.
- The shipment, feature, and all twelve task records are archived exactly once.
- The single-writer shipment lock was released with its in-memory token. No
  stale lock or direct `backlogit shipment ship` fallback remains.

### Risky Action Record

- Proposed action: destructive named-shipment cascade close plus
  operator-approved `239.010-T` evidence repair.
- Action risk: `destructive`.
- Approval: explicit operator approval for `repair-evidence`, cascade close,
  removal of the untracked cross-compile binary, and closure PR merge.
- Result: `applied`; close postconditions passed and no unrelated foreign path
  was mutated.
- Rollback: revert merge `982dd209bfe01a38e9d57eb784ca111343bba839` with a
  P-009 merge revert and redeploy the previous GSD runtime artifact if a
  release signal regresses.

## Runtime and Validator Evidence

- Native Windows `go test -v -count=1 ./internal/ops/...` passed for
  `239.004-T`.
- Native Windows
  `go test -v -count=1 -run TestAcquireOSLockFileWindows ./internal/ops`
  passed for `239.012-T`.
- Linux CI `test` passed, including Ubuntu execution of the cross-platform
  review-lock suite.
- Linux `go build ./...`, Linux `go vet ./...`, and Darwin arm64
  `CGO_ENABLED=0` CLI build passed for the lock surface.
- PR `#114` CI passed: `detect code changes`, `markdownlint`, `pipeline-topology
  (ambient)`, `test`, `copilot-review (P-018)`, and `ci gate`.
- Clean candidate-snapshot CLI build/help, line-ending, manifest, and
  verify-workspace probes passed with zero checksum drift.
- Runtime report:
  `docs/closure/2026-11-22-246-s-runtime-verification.md`.
- Structured probe disposition:
  - Candidate clean-snapshot build and CLI help: expected exit 0; observed exit
    0; verdict `PASS`.
  - Required line-ending, checksum, and workspace verification: expected zero
    drift/blockers; observed zero; verdict `PASS`.
  - Native Windows targeted lock probes for `239.004-T` and `239.012-T`:
    expected PASS; observed PASS; verdict `PASS`.
  - Ubuntu PR `#114` full `test` and `ci gate`: expected GREEN; observed GREEN;
    verdict `PASS`.
  - Native Windows full-suite snapshot: expected full PASS; observed
    `internal/deploy` atomic-rename `Access is denied`, KBDB direct-stdio EOF,
    and verification-snapshot temp-path `NAME_MAX` failures. Verdict
    `ACCEPTED VERIFICATION LIMITATION`, not a closure condition: native
    Windows targeted lock tests passed, and the required Ubuntu full suite,
    P-018 job, and `ci gate` passed at the feature PR HEAD. The deploy rename
    gap is carried by `82469288`; the KBDB EOF and `NAME_MAX` failures were
    snapshot-host limitations, not reproduced by the required CI environment.
  - Stock macOS Bash 3.2 and BSD `stat` manual checkpoint: expected platform
    execution, not available on this Windows host; verdict `POST-RELEASE
    MONITORING`, not a closure condition. Required Linux behavior and
    cross-platform builds/vet passed; the next normal macOS operator startup is
    the named post-release observation.
- The CLI is the required runtime surface. Monitoring is operator-observed:
  startup containment, CLI build/help, manifest verification, and lock
  contention must remain failure-free. A failed startup-refusal invariant,
  unexpected lock contention, CLI help/build regression, or manifest drift is
  a rollback trigger.
- Validation owner: Ship/repository operator. Window: CI plus the next normal
  Windows and stock-macOS operator startup.

## Review Metrics

PR `#114` had four Copilot reviews at four distinct feature heads: two
finding-bearing reviews and two continuation records with zero open findings.
All three distinct findings escaped both the pre-PR local review and CI and
were dispositioned through the hosted review workflow.

| Review | Observed head | Finding record | First detected | Fixed / dispositioned | Duration |
|---|---|---|---|---|---|
| `6009934079` | `c311dc5d3fa510a0383d87268b7003e5fc4e0097` | threads `PRRT_kwDOVWDC_s66fkMB` (`RC-3`) and `PRRT_kwDOVWDC_s66fkMM` (`unclassified`) | `2026-11-22T03:05:14Z` / `03:05:15Z` | `28d6f2cd` at `03:38:00Z` / `03:38:07Z` | `32m46s` / `32m52s` |
| `6010115219` | `28d6f2cd355e2fb774d1a167c3af329d03ed2066` | body finding, `unclassified` | `2026-11-22T03:42:23Z` | `00036bbb`; disposition at `2026-11-22T04:09:06Z` | `26m43s` |
| `6010258829` | `00036bbb68026bfa9c090478a0419d8617d8776f` | zero open findings; continuation record | `2026-11-22T04:12:14Z` | current code carried to final head | `0 open` |
| `6010381833` | `c2d2faa531004092dbfdad8768b88abaeec38f6f` | zero open findings; final current-head review record | `2026-11-22T04:40:18Z` | P-018 PASS | `0 open` |

Five workflow metrics:

- Recurrence rate: `3 / 3 = 1.00`; zero repeated intra-PR findings.
- First-detected phase: hosted review for `3 / 3` findings.
- Escaped-to-hosted-review: raw hosted detections `3`; checklist-mapped
  escapes `1 of 3`, because only the root-junction finding maps to the `RC-3`
  producer-contract proactive check. The case-variant `.git` and ceiling
  separator findings remained `unclassified`.
- Time-to-disposition: `26m43s` to `32m52s`; all intervals nonnegative.
- Class coverage: one finding mapped to `RC-3`; two remained correctly
  `unclassified` because they did not match the evidence-oriented taxonomy.

Promotion: `RC-3` was appended to the existing
`docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` entry
because the finding escaped local review and CI and violated a cross-contract
identity invariant. No new root-cause class was created.

## P-020 Compaction

Mandatory `compact-context target: all` completed with `compaction_status:
done`.

- Compacted Ship memory:
  `docs/memory/compacted/2026-11-22-246-s-post-merge-closure-compacted.md`.
- Archived verbose memory:
  `docs/archive/memory/246-s-post-merge-closure-memory.md`.
- Decided plan:
  `docs/plans/2026-11-22-wave1-246s-stabilization-and-startup-temp-decided-plan.md`.
- Archived verbose plan and relocation stub preserve prior references.

## Documentation Audit

**AUDIT_FINDINGS_RESOLVED**. Immutable post-remediation candidate tree
`0e57edc6c2d92525b454423a26d55472fb234b1e` passed all ten audit categories with
`P0=0`, `P1=0`, `P2=0`, and `P3=0`. The committed closure delta was then observed
at `7afc49a6207d492e2a65fb9dd1dc8ab690f1e17e` and received the same
`AUDIT_FINDINGS_RESOLVED` verdict with zero P0/P1/P2/P3. The substantive PR #115
remediation commit was separately observed at
`fa4628e177d78a1482c45b1ff1e12d2140335b28` and received
`AUDIT_FINDINGS_RESOLVED`, again with zero P0/P1/P2/P3. These are historical
observed revisions/candidates, not the current closure PR HEAD; the mutable PR
body carries current-HEAD readiness.

## Source Artifact Cleanup

- `239-F` declares no `custom_fields.source_stash_id`: outcome `none`.
- `239-F` declares no `custom_fields.source_deliberation_id`: outcome `none`.
- The linked-deliberation disposition report was empty:
  `DISPOSITION_COMPLETE`, zero archived, zero retained, zero unresolved.
- Ship performed zero independent source-stash and zero independent
  source-deliberation archival operations.

## Follow-Ups

Active deferred/source entries preserved for Stage disposition:

- `266FA048`
- `0E1BD25A`
- `DFAE249E`
- `F4CA2DB7`
- `ED58AA34`
- `D7AB45CF`
- `E17152B7`
- `F77640A3`
- `A4896BA1`
- `D77D4B00`
- `EF9402A4`
- `B2E20BBF`
- `2BF2ABC0`
- `03ADCC69`
- `F4078D0A`
- `CF41AB28`
- `5D787D70`
- `9916EA4C`
- `82469288`
- `657E396F`

Operator intake `1BA1B6E2` is included in `.backlogit/stash.jsonl` as P-011
carry-forward state and remains for Stage triage.

## Outcome

Operational closure is **READY**. Releasability evidence is satisfied,
`conditions: []` is empty, compaction is complete, and the shipment remains
closed with a pass verdict in the final cascade evidence.
