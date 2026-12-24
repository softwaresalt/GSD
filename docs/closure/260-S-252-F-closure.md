---
shipment_id: "260-S"
feature_id: "252-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "degraded"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: 9dcefbeecbf313ed5b4eacae6fce487e1af4e00d
close_path: "cascade"
close_evidence: docs/closure/evidence/260-S-252-F-close-evidence.json
conditions:
  - condition: "The deferred follow-ups, open stashes, review P2 list, deviations and the Backlogit final-newline defect (5E735C47) are disclosed to Stage."
    satisfied: true
    evidence: "docs/closure/260-S-252-F-closure.md#follow-ups"
---

# 260-S / 252-F In-Branch Operational Closure

## Summary

Shipment `260-S` (combined PR mode, pull request `#149`, branch `feat/hermetic-git-binding-fixtures`) closes three
features and eleven manifest items (three features and eight tasks):

| Feature | Items | Purpose |
| --- | --- | --- |
| `252-F` | `252.001-T` | Isolate the branch-binding test fixtures from ambient Git discovery without changing production Git discovery (a private per-call binding worker takes an explicit candidate probe; the public `BindShipmentBranch` always forwards the real ancestor-aware probe). |
| `253-F` | `253.001-T`..`253.005-T` | Prerequisite for `252.001-T`: replace the hard-coded `1800*time.Second` selective-test deadline in `internal/testgraph` with a graph-relative per-attempt budget (75-minute per-attempt ceiling as a `min()` clamp, never a total deadline), bounded retry on child-deadline expiry only, a `procexec` cleanup-failure sentinel, additive telemetry and a typed `test budget exhausted:` outcome. |
| `254-F` | `254.001-T`, `254.002-T` | Close-gate fix found while closing this shipment: resolve shipment membership at the precheck HEAD (File Budgets still read at the anchor), with a parent-read hardening, and carry post-anchor Backlogit lifecycle moves forward. |

Pull request `#149` is the mutable readiness surface; this record does not assert that it has merged.

The immutable last code-affecting revision is `9dcefbeecbf313ed5b4eacae6fce487e1af4e00d`, the review-fix commit that
changes only `internal/workflow/lineage.go` and `internal/workflow/lineage_membership_test.go`.

## Recovery and close evidence

- **Anchor and CI proof.** The anchor `9dcefbe` was never pushed or CI-tested on its own. Its CI proof is its
  lifecycle-only descendant `e8db4e085e3a4c81cab69c0014499aecb580d8ad`, the single commit after the anchor, which only
  moves `254-F` from the queue to the archive (`.backlogit/queue/254-F.md` to `.backlogit/archive/254-F.md`) and
  changes no code. Hosted CI on `e8db4e0` (run `51487498838`) passed all nine checks: `Analyze (actions)`,
  `Analyze (go)`, `CodeQL`, `ci gate`, `copilot-review (P-018)`, `detect code changes`, `markdownlint`,
  `pipeline-topology (ambient)` and `test`.
- **First close finding.** The first `close-bundle --dry-run` failed with `unsupportedNativeSafeClose`. A classify-only
  run selected `SAFE_CLOSE` (reason `MANIFEST_MEMBER_NOT_TERMINAL`) because feature `253-F` was still `queued`. With
  operator authorization it was moved `queued`, `active`, `done` (it relocated to the archive; commit `7c402c4`), after
  which a replace-pre-close classify run returned `CASCADE`.
- **Second blocker.** The first mutating close failed with `pre-close review receipt eligibility: review-fix commit
  changes path internal/testgraph/testgraph.go outside the shipment File Budget`. The old anchor `d40bd43` predates the
  manifest commit `8327301` that added the 253 members, so membership resolved at the anchor excluded them. This was a
  gate defect, fixed by the `254-F` series (below), not by a waiver or a File Budget change.
- **Held stale record.** The earlier `pre_close` evidence record (anchor `d40bd43`, SHA-256
  `29949D3E7D5DAE5DD688E0FBA492694523E28444A1BD4DEB88BB4131F891B1FA`) was moved, byte-identical and uncommitted, to
  `.gsd/runtime/scratch/held/260-S-252-F-close-evidence.stale.json` so pre-PR could run on a clean tree. It is not part
  of this closure.
- **Final close.** A fresh classify-only run at anchor `9dcefbe` returned `CASCADE`, engine `VERIFIED` (Backlogit
  1.13.0), reason `ELIGIBLE_CASCADE_SHIP`, qualifying features `252-F`, `253-F`, `254-F`, and no out-of-manifest
  descendants. The operator-approved `close-bundle --in-branch --allow-cascade` apply ran once (`--timeout 2100`),
  exited 0 after 5m56s, and recorded postcondition `pass` at
  `docs/closure/evidence/260-S-252-F-close-evidence.json` (SHA-256
  `EE4ACAEFA79A3951EE7E68B7F157193E6E167DD1FEE4A36653C49D061D875A7E`), phase `post_close`, `mutation_state: completed`,
  `session_transition: complete`.
- **Archived items.** `252-F`, `252.001-T`, `253-F`, `253.001-T`..`253.005-T`, `254-F`, `254.001-T` and `254.002-T`
  are archive-resident with `status: archived` and `archived_status: done`. Shipment `260-S` is archived with
  `archived_status: shipped`. The linked deliberation `048-DL` was retained (description mention only, nothing applied)
  and is unchanged.

## Invariants and validator evidence

- Session lease `ship-260s-orch-20261223T025508Z` is in phase `in_branch_closed`; release is a merge-time step.
- **Task evidence.** Each task has a leaf-snapshot `gsd gate leaf-diff` verification, `gsd workflow task-finish`
  (exit 0) and a rubber-duck receipt (`PASS`, `P0=0, P1=0`). Commits: `252.001-T` `f7f4afb`; `253.001-T` `b6a7eae`,
  `253.002-T` `430f6cb`, `253.003-T` `0e063f4`, `253.004-T` `a52a5c9`, `253.005-T` `96245c7`; `254.001-T` `e6ed7b8`,
  `254.002-T` `d0b43a8`. Lifecycle commits after the code anchor: `e837bd2` and `e8db4e0`.
- **Review-fix cycles and extension grant.** The durable review receipt `.gsd/runtime/receipts/review/260-S.json`
  records `fix_cycles_completed: 3`, `extensions_granted_total: 1`, 24 attestations and `fix_commits` `af3b5c0`,
  `c09c819`, `d40bd43`, `9dcefbe`. Cycles one and two were the 253 and 252 end-of-ship review fixes (the rubber-duck
  P1 about a cold single-target seed budget was deferred under P-021 C2 to stash `D3CDFE72`). The 254 delta review found
  one in-scope P1, `security-reviewer:1`: the anchor commit itself could create or change the task record that then
  authorizes its own out-of-budget delta. The operator granted `FIX_IN_SCOPE` with `GRANT_EXTENSION` (+1 cycle, grant
  `260-S-20261224-anchor-authored-record-plus1`, owned paths `lineage.go` and `lineage_membership_test.go`). `9dcefbe`
  fixes it with a failing-first test (`TestCloseReceiptMembershipRejectsTaskRecordAuthoredByAnchor`): a HEAD-only member
  counts only if its task record exists at the anchor's parent and is byte-identical at the anchor. The full
  `internal/workflow` package, lint and vet passed, and the delta review (Security, Correctness, Go) passed with
  `P0=0, P1=0`. The receipt records the grant as a `CONTINUE` budget decision with `grant_applied: true` and the pass-4
  attestations at `9dcefbe`.
- **Pre-PR and verify.** At `e8db4e0` with the rebuilt `.bin/gsd.exe` (SHA-256 `D97CADB4…6A7B`): `gsd workflow pre-pr
  --shipment 260-S` passed in 25m10s (host `-p 4`, no flake recoveries, no retries) and `gsd ship verify --shipment
  260-S` passed in 63s (pre-PR receipt reused, 5 of 5 pre-review detectors, 0 findings). `gsd gate pre-review --base
  main` before the lifecycle commit reported 0 findings.
- **Environment.** Local runs pinned `GSD_TEST_BACKLOGIT` to the published v1.13.0 fixture and `TEMP`/`TMP`/`TMPDIR`/
  `GOTMPDIR` to the long `.gsd/runtime/tmp/gotmp` path; short 8.3 `TEMP` paths break four `TestEngramFirstImpact*`
  tests even at baseline.
- **Bootstrap build.** The 253 tasks were verified with a scratch-built `gsd` binary because the pre-fix binary's
  1800-second deadline could not run the 24-package selection. Pre-PR lineage accepted the bootstrap-binary and
  rebuilt-binary task receipts.
- **Hosted CI.** Green at `c0d9987`, at `e8db4e0` and at the closure commit `50d8bf0` (nine of nine checks each). The
  earlier `c8c89bf` run failed on the `markdownlint` job (and the aggregate `ci gate` that depends on it), fixed by
  Stage in `c0d9987`.

## Deviations

- **252.001-T re-execution.** `252.001-T` was re-executed under the approved route-1 plan with a bootstrap build: a
  revert-then-reapply bracket (`62cdd5b`, `aff5a22`, `b67711f`, `f7f4afb`) after its prerequisite `253` series made the
  selective-test run feasible. No history was rewritten.
- **Failed first 253.001-T window.** `b91f20f` and its revert `e994cba` (an environment failure, not a defect),
  re-applied as `b6a7eae` under a fresh snapshot.
- **No formal harness scaffold or RED record** for `253.002-T`..`253.005-T`: tests were written first by subagents in a
  scratch copy and the AST regression test was observed failing on the old constant. `254.001-T` and `254.002-T`
  followed the `saw_red` to `green_after_red` record.
- **Timing tolerances widened** to remove races without changing assertions (`exec_test.go`, `timeout_runner_test.go`,
  the small-graph test seed).
- **One-time operator-authorized final-newline exceptions.** Backlogit's writer strips a final newline (stash
  `5E735C47`). The operator authorized restoring it for `.backlogit/queue/253-F.md`, the `254` series queue records, and
  the five archive records `253.001-T`..`253.005-T` after the cascade archived them without one. Stage performed the
  restores; Ship made no manual edits to Backlogit records. Heading normalization of four immutable review manifests
  (single H1) and the operator's deletion of `.github/github-app.yml` were also one-time exceptions.
- **Held scratch files.** `testgraph-attempt1.md` and `testgraph-attempt2.md` stay under
  `.gsd/runtime/scratch/held/review-scratch/` and are not part of the shipment.
- **Mid-flight additions.** Both series were added to the shipment manifest after Ship started, but with different
  ordering. The `254` series was amended in before any implementation: Stage committed its membership (`628b0e0`)
  before Ship's first code commit (`e6ed7b8`), and its other Stage commits are `2b9c167`, `3eb0492` and `ae98393`. The
  `253` prerequisite series was amended in late: its membership landed in Ship's lifecycle commit `8327301`, after its
  code and review-fix commits (`b6a7eae`..`96245c7`, `f7f4afb`, `af3b5c0`, `c09c819`, `d40bd43`), so at the original
  anchor `d40bd43` the manifest listed only `252-F` and `252.001-T`. That retrospective membership is exactly the
  close-gate defect fixed by the `254` series; it is not prior authorization.
- **Review routing.** `distinct_model_routes: 3` records declared agent routing, not runtime attestation.

## Pre-deploy and rollout path

The release path is merge-only. No deployment, migration, service process or data transition is part of this shipment.
Before merge: wait for green hosted CI on the head to be merged (each push re-arms it), pass the P-014 readiness and
P-018 Copilot completion gates for that head, and merge with a merge commit (P-009). The pull request was promoted from
Draft after the closure commit. No post-merge git commit is permitted in combined mode.

## Healthy, failure, and monitoring signals

Healthy operation: selective test runs use the graph-relative per-attempt budget (no constant total deadline); a
branch-binding test never discovers an ambient repository; the close-receipt gate accepts the shipment's members at the
precheck HEAD and rejects a task record authored or changed by the anchor itself.

Failure signals: a `test budget exhausted:` outcome on a warm graph, an orphaned child process after a retry, a
branch-binding test result that depends on the host repository, or a close attempt that accepts an anchor-authored
task record. Monitor the pull request CI, the two-parent merge and the first full `main` CI run.

## Validation and rollback

- Owner: Ship/operator.
- Validation window: current-head CI, P-014/P-018 completion, the two-parent merge, and the first full `main` CI run.
- Rollback trigger: a protected behavior above regresses after merge.
- Rollback procedure: revert the resulting two-parent merge commit under P-009 merge-commit discipline and retain the
  receipts and closure evidence.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `CC970366` (source stash of the 253 series) | archive pending; not retired by this closure (Stage-owned) |
| `048-DL` | retained: description mention only, nothing applied |
| other manifest items | no additional `source_stash_id` or `source_deliberation_id` declared |

The close evidence records the retained `048-DL` disposition with `applied_count: 0`.

## Compaction

`compaction_status: degraded`. The P-020 preflight ran read-only with `gsd compact-context --check --format toon`:
`candidates_found: true`, reason `threshold_candidates`, 55 candidate paths (mostly historical post-merge closure
records, `docs/closure/163-S-155-F-post-merge-closure.md` through `docs/closure/259-S-251-F-closure.md`, plus
`docs/memory/compacted/2026-12-07-253-s-compacted.md`), 370 files and 7,776,790 bytes against thresholds of 14 days,
40 files and 500 KiB. No completed-work memory artifact for `260-S` was consolidated and the destructive compaction was
deliberately not run: it would rewrite or retire historical artifacts outside this shipment's scope, and the operator
did not authorize it for this closure. The check invocation satisfies the combined-mode floor; the compaction itself is
deferred, and this record does not claim it ran.

## Documentation consistency audit

Outcome: `AUDIT_FINDINGS_RESOLVED`.

The audit (all ten categories of `.github/instructions/shipment-documentation-audit.instructions.md`) was applied
directly by Ship to this record, the close evidence record and the pull request body. This record and the evidence JSON
were first committed in `50d8bf0`; the audit read them as the candidate files (their SHA-256 values were re-verified
unchanged when they were staged for that commit), so the audited closure tree is the tree of `50d8bf0`, with
`9dcefbeecbf313ed5b4eacae6fce487e1af4e00d` as the observed code revision and anchor, and
`e8db4e085e3a4c81cab69c0014499aecb580d8ad` as that anchor's lifecycle-only CI-proof descendant. The later Stage-only
commit `a694cb1` (resolution of checkpoint `20261223-015028` and a stash entry) came after this audit and was not part
of it. A bounded delta re-audit of the wording corrections made for the Copilot review of pull request `#149` was
applied to the candidate before it was committed. Every cited commit resolved to the stated subject, the cited
stash identifiers exist as active stash entries, and the status values (`READY_WITH_CONDITIONS`, `degraded`, `cascade`,
`in_branch_closed`) agree across frontmatter, headings and prose. Three in-scope findings were fixed in the candidate
before it was committed: the manifest count wording (now "eleven manifest items (three features and eight tasks)"), a
stale "planned" delta re-audit sentence, and an imprecise description of the earlier `c8c89bf` CI failure. Two further
findings from the Copilot review of `50d8bf0` were corrected afterwards: the late-versus-early manifest-membership
chronology for the `253` and `254` series, and the tree this audit is bound to. Advisory notes, kept in the pull
request notes with no stash write: several evidence pointers name machine-local files under the git-ignored
`.gsd/runtime/` tree (the review receipt, the pre-PR receipt and the held stale evidence record) that are not on the
committed tree, and the shipment's merge-time lease release cannot be recorded in this immutable record.

## Follow-ups

Review P2 list from the 254 delta review (no stash writes):

1. Post-anchor carry-forward allows any growth of the shipment's `custom_fields.items` (no subset check against the
   anchor items).
2. Two U1 tests tolerate the carry-forward error instead of asserting it.
3. Git read errors during validation are reported as "not validated" rather than as a hard error.
4. A Backlogit item created or deleted after the anchor is refused without a clear message.
5. The backlog-root routing change that skips the prose exception is untested.
6. The File Budget heading regex duplicates the one in the gates package.
7. P3: a root-commit anchor fails closed with no test; error shadowing could be flattened with a helper.

Open stashes and residual risks:

- `D3CDFE72` (deferred under P-021 C2): default seed calibration. A single cold heavy-package selection can exhaust the
  default 125-second first budget (245-second cap) on a cold workspace, and timed-out runs record no durations.
- `C78FE219`: the 75-minute per-attempt ceiling exceeds the repository's unchanged 45-minute stall rule.
- `5C59FB86`: controller writes inside a leaf window count as out-of-surface delta.
- `A6899162`: load-sensitive local flake class, next to `internal/deploy`
  `TestProvisionAdoptsLegacyKBDBAndRetainsManagedTargetOffline` and `internal/startupscript` containment tests.
- `32F1F054`: close runbook gaps, including the SKILL.md and template notes for the `254` behavior.
- `5E735C47`: Backlogit's serializer drops the final newline when it rewrites or archives a record (observed on
  `253-F`, the `254` queue records and the five archived `253.00x` records).
- `CC970366`: source stash of the 253 series; archive pending with Stage.
- `readP90DurationsByNode` still accepts NaN/Inf TSV rows (predates this shipment); `d40bd43` makes only the max-merge
  ignore them.
- Other 253/252 review P2/P3 notes (test hygiene, Unix process-group cleanup wait, stale Stage-record wording) are in
  the review-cycle receipt.

Runbook gaps found while closing: a `queued` member feature makes the classifier select `SAFE_CLOSE`, and the in-branch
safe close is unsupported; the dry-run output is blank on that path; classify-only evidence from an older anchor is
stale and must be replaced, and it dirties the tree for pre-PR; the receipt-eligibility gate resolved membership at the
anchor before `254-F`; and the apply needs `--timeout` near the evidence's `recommended_timeout_budget` (2010 seconds).
These are tracked in `32F1F054`.

These disclosures remain open outside the shipment and do not clear or alter the in-scope `P0=0, P1=0` result.

## Releasability

`READY_WITH_CONDITIONS`. Build, lint, targeted and full-package tests, local pre-PR and `ship verify` at `e8db4e0`,
hosted CI at the code anchor's lifecycle-only descendant, close-bundle verification (cascade, postcondition `pass`),
the P-020 read-only preflight, documentation audit and local review passed. The following remain open and are
deliberately not listed as satisfied conditions: green hosted CI on the head to be merged; the P-014 readiness record
and the P-018 Copilot completion gate for that head (the Copilot review of `50d8bf0` left findings that Stage and the
operator are dispositioning); the P-020 compaction,
which is deferred (`compaction_status: degraded`); and the merge-commit path (P-009) followed by the merge-time lease
release.
