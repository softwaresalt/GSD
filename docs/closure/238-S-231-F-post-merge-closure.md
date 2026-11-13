---
title: "238-S / 231-F post-merge operational closure"
doc_type: closure
date: "2026-11-13"
shipment_id: "238-S"
feature_id: "231-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "014b78734338dca7e1ecb2186255467485e44c11"
last_code_affecting_head: "35a63c8de4efff1e373446e7e39e2f7c119b8f59"
feature_pr: 89
close_path: "cascade"
close_evidence: "docs/closure/evidence/238-S-231-F-close-evidence.json"
conditions: []
---

# 238-S / 231-F Post-Merge Closure

## Summary

- Feature PR #89 (`feat/238-s-post-237-s-engine-compatibility-reference`)
  merged at `2026-11-13T16:47:53Z` as
  `014b78734338dca7e1ecb2186255467485e44c11`.
- Its last code-affecting head is
  `35a63c8de4efff1e373446e7e39e2f7c119b8f59` (review fix for nested submodule
  ignore handling); the later PR head `111ecaba557de8fb573bab475d4b09fbd4cda0a1`
  is a backlog capture only.
- The release delivers ten tasks (`231.001-T` through `231.010-T`):
  independent flat/nested YAML engine-layer decoding, target-workspace
  propagation in `verify-workspace` and shipment close, observation-set
  separation, Windows supervisor liveness and helper cleanup, the
  `references/` Go module and test-graph boundary, `golangci-lint` v2
  configuration validation, clean-submodule gitlink fingerprinting in the
  docs-only checker, configurable KBDB conformance timeouts, startup-sidecar
  test hardening, and historical 237-S / 230-F provenance disposition.

These are immutable implementation observations. This closure document does
not claim its own commit identity or current PR readiness; the closure PR
body carries current-HEAD readiness and hosted-review state.

## Closure Execution

The CLI classified `CASCADE`, engine `VERIFIED` (backlogit 1.13.0, commit
`5d47e8d`, CLI surface), selected `cascade`, and the `--classify-only` run
recorded the pre-mutation evidence. The Step 0(d) agreement check is **not
recorded as `agreed`**: this closure missed the skill's requirement that the
compared Pre-Mode report be returned by a Pre-Mode run inside the same lock
hold (see the disclosed deviation below). The report
`.backlogit/reconcile/238-S-pre-20261113T173051Z.md` and the evidence record
do show equal content (classifier verdict `CASCADE`, qualifying set `[231-F]`),
but that equality was checked outside the required lock hold.

The separately operator-authorized destructive close (ActionResult: applied;
per-closure approval, not inherited from the dark-mode merge pre-authorization)
used `gsd shipment cascade-close --detach` with `--timeout 2010`
(`B = ceil(1.5 * (800 + 45 * 12)) = 2010 s`, equal to the recorded
`recommended_timeout_budget`) and was polled to a final exit 0. It ran from
`2026-11-13T17:31:20.373578Z` to `2026-11-13T17:34:43.776355Z` (203.4 s), and
the evidence JSON records `post_close`, `mutation_state: completed`, and
postconditions `pass` with zero unexpected mutations. Detach and poll exit 9
results were treated only as "still running".

The reconcile lock on `.backlogit/queue/238-S.md` was held from before the
detached start, through a fingerprint re-verification of all eleven manifest
members against the evidence record (zero drift), through the close and the
archive checks, and was released with its in-memory token. Releasing reported
that the target path was already archived, which is expected after the
shipment moved.

**Disclosed deviation (Step 0(d) / Pre-Mode lock hold).** The lock token
cannot persist across separate tool invocations, so the pre-close Pre-Mode
report was authored from read-only observation at 17:30:51Z, before the lock
was acquired, rather than by a Pre-Mode run inside the same lock hold. The
in-lock fingerprint check covered only the eleven known members' bytes, not
new manifest changes, orphans, or new descendants, so it does not substitute
for the required report. Compensating evidence, none of which restores the
missing same-lock report: the mutating command itself re-checked the
`cascade`-selected `--classify-only` record and the engine before invoking,
and its own `post_close.bundle.pre_classification` captured at execution
records qualifying set `[231-F]`, an empty out-of-manifest descendant set,
and no unsafe live children. The destructive close was not and will not be
rerun to recreate historical evidence. No operator disposition of this
deviation has been obtained yet; it is reported to the Orchestrator and the
operator for acknowledgment and captured as follow-up `382E0D40` for Stage
triage (a lock-holding wrapper that can run Pre-Mode, the close, and
Post-Mode in one lock hold).

All eleven manifest members and the shipment are archived. The feature and ten
tasks now carry `archived_status: done` (recorded as `null` before the
close); the shipment carries `archived_status: shipped`. All task parents remain `231-F`.

Empty-set disposition: **DISPOSITION_COMPLETE**, zero deliberation archivals
(`.backlogit/reconcile/238-S-disposition-20261113T173701Z.md`). Post-mode
returned **PROCEED** (`.backlogit/reconcile/238-S-post-20261113T173701Z.md`);
there are no queue twins or archive deletions. No archive restore, force, or
pair-lock deletion was performed.

## Review Metrics (Step 6b Compound Checkpoint)

| PR / review / observed head | Source | Class | Severity | Disposition |
|---|---|---|---|---|
| #89 / review 5894569653 / `e4e711913377fdff63ca295f363d0ab1b2513c0a` | Thread (nested submodule ignore handling) + body | none (code defect; RC-1 to RC-12 describe documentation/evidence defects) | not severity-tagged | Fixed in `35a63c8`, reply 16:41:07Z, resolved |
| #89 / review 5894569653 / `e4e711913377fdff63ca295f363d0ab1b2513c0a` | Thread (lint default set) + body | none (scope deferral) | not severity-tagged | Deferred as `238B4BF7` under P-021 C1, reply 16:41:10Z, resolved |

Round 2 (review 5894781661 at `111ecaba557de8fb573bab475d4b09fbd4cda0a1`,
16:45:17Z) was clean (approval recommended). Times are UTC on 2026-11-13;
round 1 threads were published at 16:28:40Z and 16:28:41Z.

- **Recurrence rate:** 0/2 (0.0%), no class repeated.
- **First-detected phase:** hosted review for both findings; local-review
  and audit corrections are in the runtime evidence report and excluded from
  this denominator.
- **Escaped-to-hosted-review count:** 2 distinct findings.
- **Time-to-disposition:** 12m27s and 12m29s; both nonnegative. The second
  measures a captured deferral, not remediation.
- **Class coverage:** 0/12 taxonomy classes.
- **Promotion:** no class meets the bounded five-signal threshold, so no
  `docs/compound/` entry is appended or created for this shipment.

## Releasability

**READY** for operational closure, with explicit nonblocking residual risks
and named Stage data-currency blockers in Follow-ups. No open machine-read
closure condition exists (`conditions: []`). This is not a claim that the
deferred defects have been fixed. Merge-readiness of the feature PR was
**READY_WITH_FOLLOWUPS** at its reviewed HEAD.

### Structured Validator Evidence

| Field | Evidence |
|---|---|
| Surface / adapter / mode | CLI / command / auto, as declared in `.gsd/workspace-profile.yaml` |
| Contract | Required CLI surface, minimum PASS, help smoke required; no manual checkpoints |
| Environment | Repository-root cwd, rebuilt `.bin/gsd.exe`, portable Git path, workspace-local TEMP/TMP |
| Required probe | `gsd --help`: PASS, recorded in `docs/closure/runtime-verification-238-s-2026-11-11.md` |
| Build and tests | `go build` exit 0; `go test ./...` 23/23 packages PASS; `golangci-lint run` 0 issues; `gofmt -l` 0 files; `verify-workspace` PASS; `gsd gate line-endings` `crlf_count: 0` (feature PR evidence) |
| Closure-time probes | `gsd gate pipeline-topology --phase lifecycle` exit 0 before closure; `gsd checkpoint scan --json` zero blocking records |
| Destructive-action probe | Authorized cascade command: exit 0; native archive postconditions pass |
| Manual checkpoints | None required; none fabricated |
| Blocked prerequisites | None for closure; Engram and KBDB unavailable, file-based fallbacks used |
| Runtime verdict | PASS_WITH_FOLLOW_UP, preserving the implementation's recorded limitations |
| Historical evidence | `docs/closure/runtime-verification-238-s-2026-11-11.md` |

- **Invariants:** target-workspace engine settings drive compatibility
  reporting; flat and nested engine layers decode independently; nested
  submodule changes cannot hide behind ignore settings in docs-only
  fingerprints; cascade archive postconditions fail closed.
- **Pre-deploy audit / rollout:** merged source and YAML only, then CLI
  rebuild and guarded close; no service deployment, tag, or package publish
  is required by this shipment.
- **Owner / validation window:** repository operator, with Ship performing
  closure-time checks; observe this closure and the first subsequent
  `verify-workspace` and `sync-main` invocation after the closure PR merges.
- **Monitoring / healthy signals:** deterministic CLI JSON, CI and
  regression results, expected engine selection, archive postconditions.
  No daemon, production dashboard, or external monitoring is applicable.
- **Failure signals / rollback trigger:** wrong target-workspace engine
  verdict, spurious docs-only baseline acceptance, supervisor liveness
  misreports, or archive drift. Stop affected operations and preserve
  recovery evidence.
- **Rollback:** operator-approved revert PRs, using `git revert -m 1` for
  the merge commit after reviewing the target; never reset or discard
  foreign changes to force convergence.
- **Risky action:** ProposedAction was the named-shipment cascade archive;
  ActionRisk destructive; explicit per-closure operator authorization;
  ActionResult applied with native postconditions pass.

## Documentation audit

**AUDIT_FOLLOWUPS**, under
`.github/instructions/shipment-documentation-audit.instructions.md`, with the
shipment audit evidence at `docs/closure/runtime-verification-238-s-2026-11-11.md`.
In-scope findings were fixed before readiness; out-of-scope findings were
captured as `C425C777`, `E3F687A1`, `9DCE6DAE`, `3F04A4C4`, `A503F95D`,
`C06ED1AE`, `F7443620`, and `1EE7E1F1`. The closure delta (this artifact, the
close evidence, the reconcile reports, the archive moves, and the compacted
memory) received a bounded delta re-audit against the candidate tree before
publication; its result is carried in the mutable closure PR readiness block.
This section does not claim correction of Stage-owned sources. None of the
deferred IDs changes or contradicts `closure_status`, `compaction_status`, or
`conditions[].satisfied`.

## Source artifact cleanup

The archived `231-F` declares neither `custom_fields.source_stash_id` nor
`custom_fields.source_deliberation_id`: both outcomes are **none**. All 15
stash entries named for cleanup by the operator (`5C1888FB`, `5A8ADF7B`,
`3420320E`, `ECFEEEBB`, `65683A87`, `A20B041A`, `264A3836`, `28320D0E`,
`45CCBF59`, `399B5BEE`, `3BF63C7A`, `8F30C7A9`, `F9F532F7`, `AC6379EC`,
`7AC860FA`) were verified present only in `.backlogit/archive/stash.jsonl` and
absent from the active stash, so they were skipped as already archived.
Ship performed **0 stash archivals and 0 deliberation archivals**. All Stage
plan, decision, and review artifacts remain untouched.

The evidence JSON records
`pre_close.linked_deliberation_disposition.entries: []`; the completed
disposition report records `linked_deliberation_disposition: []` and
`unresolved_references: []`. No retained-outcome reason code or stranded
deliberation advisory is invented for an empty set.

## Follow-ups

At `238-S` closure (`2880a77b568adb01988785111bf53d02b994cf4a`), fourteen pre-existing entries remained active in `.backlogit/stash.jsonl` alongside one new closure follow-up (`382E0D40`). During `239-S` Stage triage and deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`), all **eight** Stage-owned data-currency and provenance blockers (`C425C777`, `E3F687A1`, `9DCE6DAE`, `3F04A4C4`, `A503F95D`, `C06ED1AE`, `D20DC8E6`, and `F7443620`) were reconciled and **archived** in `.backlogit/archive/stash.jsonl`, leaving **six** pre-existing Ship/code follow-ups (`D65CAF5A`, `7BF118CB`, `57C7F521`, `D79171F2`, `1EE7E1F1`, and `238B4BF7`) plus `382E0D40` active in `.backlogit/stash.jsonl`.

| ID | Current Status | Residual risk / named blocker & `239-S` Stage disposition |
|---|---|---|
| `D65CAF5A` | Active in `.backlogit/stash.jsonl` | Intermittent orphaned-descendant failures in the MCP stdio conformance mock-server test under whole-suite load |
| `D20DC8E6` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | References directory exclusion in the test graph should be restricted to intended external references — **Resolved & Archived**: verified resolved on `main` by commit `f620629d2053bd1dedc8cc52d85581df416c5503` in `internal/testgraph/testgraph.go` (`ignoredWalkDir` and `shouldExcludeNestedModuleDir` exclude `"references"` only at the top-level `<workspace>/references` path, covered by unit tests in `internal/testgraph/testgraph_test.go`); reconciled and archived with `C06ED1AE` in `239-S` Stage deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `7BF118CB` | Active in `.backlogit/stash.jsonl` | Docs-only gitlink fingerprints and dirty nested submodules hidden by ignore configuration (partly addressed by `35a63c8`; entry remains Stage-owned) |
| `57C7F521` | Active in `.backlogit/stash.jsonl` | Go instruction template range-over-function guidance needs Go 1.23 qualification |
| `D79171F2` | Active in `.backlogit/stash.jsonl` | Observation-set baseline invariance for non-manifest parents and siblings across cascade close |
| `C425C777` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage data-currency blocker: 238-S intake report `observed_revision` — **Reconciled & Archived** in `.backlogit/reconcile/238-S-pre-20261111T231425Z.md` & `239-S` Stage deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `E3F687A1` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage data-currency blocker: `70C6BECC` companion bug report — **Reconciled & Archived** in `docs/bugs/2026-11-11-ship-upfront-harness-and-checkpoint-restore-bug-report.md` & `239-S` Stage deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `9DCE6DAE` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage data-currency blocker: 231.007-T plan verification record status — **Reconciled & Archived** in `docs/plans/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan.md` & `239-S` Stage deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `3F04A4C4` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage data-currency blocker: 231.009-T prerequisite prose — **Reconciled & Archived** in `.backlogit/archive/231.009-T.md`, `docs/plans/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan.md`, & `239-S` Stage deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `A503F95D` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage data-currency blocker: 231-F summary and source references — **Reconciled & Archived** in `.backlogit/archive/231-F.md` & `239-S` Stage deliberation (`docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `C06ED1AE` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage data-currency blocker: reassess `D20DC8E6` currency — **Reconciled & Archived** (verified resolved by commit `f620629d2053bd1dedc8cc52d85581df416c5503` in `internal/testgraph/testgraph.go`; both `C06ED1AE` and `D20DC8E6` archived in `239-S` Stage deliberation `docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`) |
| `F7443620` | **Archived in `239-S`** (`.backlogit/archive/stash.jsonl`) | Named Stage provenance blocker: reference gitlink disposition evidence — **Reconciled & Archived**: commit `f4a7f3ff6392c8d4111266d7f78abe977fa197e0` (`References updates`, authored by operator `Derek Williams <software.salt@gmail.com>` on `2026-11-12T23:00:21-08:00`) is the explicit operator-authored superproject gitlink update advancing the 9 `references/*` submodule pointers (`awesome-agents`, `awesome-copilot`, `hve-core`, `mattpocock-eng-skills`, `reality-check`, `skillopt`, `tokenmasterx`, `toon`, `waza`) on `feat/238-s-post-237-s-engine-compatibility-reference` (`PR #89`, merged in `014b78734338dca7e1ecb2186255467485e44c11`), cited by archived `stash:C69F7F35` and attested in `docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md` |
| `1EE7E1F1` | Active in `.backlogit/stash.jsonl` | Evaluate extending the observation baseline to prefix-derived sibling subtasks |
| `238B4BF7` | Active in `.backlogit/stash.jsonl` | Restore the golangci-lint standard linter set (`errcheck`, `ineffassign`, `staticcheck`, `unused`); about 39 pre-existing issues would surface |
| `382E0D40` | Active in `.backlogit/stash.jsonl` | Closure process deviation: Pre-Mode report authored before the lock hold (Step 0(d) agreement not recorded as `agreed`); lock-holding wrapper or skill amendment needed |

## Compaction (P-020)

`compact-context`, `target: all`, is invoked for this completed release unit.
Only its completed Stage and Ship session memories are selected; Stage plans,
decisions, and review artifacts are excluded by role boundary. Compaction is
**done**: the Stage original was moved with `git mv` to
`docs/archive/memory/2026-11-11-stage-238-s-engine-build-supervisor-and-provenance-hardening.md`
(LF-normalized, content otherwise unchanged), and the Ship session memory was
authored directly under `docs/archive/memory/2026-11-13-ship-238-s-post-merge-closure.md`.
Redirect stubs remain at their original `docs/memory/` paths. The summary is
`docs/memory/compacted/2026-11-13-238-s-post-237s-engine-build-supervisor-and-provenance-compacted.md`.
Plans consolidated: 0; closure records compacted: 0. No active task checkpoint
was compacted. The selected `ship` checkpoint
`checkpoint-20261113-165038.json` was resolved at restore (checkpoint files
are local backlog state and are not committed on this branch), and no active
recovery candidate remains for completed work.
