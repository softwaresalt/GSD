---
shipment_id: "178-S"
feature_id: "170-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "a785941c0264fe175a811733a569c1d125237eb9"
close_path: "cascade"
close_evidence: "docs/closure/evidence/178-S-170-F-close-evidence.json"
conditions:
  - condition: "DISCLOSURE ONLY, not engine validation: the cascade ran on backlogit 1.12.0, outside the verified 1.11 engine line, and the runner's engine_verdict is hard-coded VERIFIED. satisfied: true records only that this deviation is disclosed and tracked as stash D1B35CEC (opened by the 185-S closure); it is NOT a verification and does not discharge the P-015 engine-semantics prerequisite, which remains an operator-owned open item (operator validation of the engine line is not recorded and is not claimed)."
    satisfied: true
    evidence: "docs/closure/178-S-170-F-post-merge-closure.md#close-path-and-engine-verification-deviation"
  - condition: "Disclose the process deviation: tasks 170.001-T, 170.002-T, 170.003-T, 170.004-T and 170.010-T declare harness-surface:harness-architect but received no per-task harness-architect route label; Ship authored the RED tests and structural stubs in 170.011-T and observed them failing (commit 99d2103) before any implementation. Captured as stash 43FE0525 for Stage; the routing question itself is outstanding."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 43FE0525 and PR #41 Local Review Readiness follow-ups"
  - condition: "Disclose that the Go pipeline-topology gate was an unconditional pass before this shipment, so branch ownership is enforced only for shipment-scoped invocations; the CI ambient backstop passes no --shipment and is unchanged. Captured in stash 43FE0525 item (2); the exposure itself is outstanding."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 43FE0525 and docs/pipeline-topology-gate.md#workspace-authoritative-branch-resolution"
---

# Post-Merge Closure: 178-S / 170-F

SHIP-20 - workspace-authoritative implementation-branch resolution (stashes 86498B64 + 14F4D6F3).

## Summary

- Feature PR #41 merged to `main` as `a785941c0264fe175a811733a569c1d125237eb9` (merge commit, two parents); reviewed HEAD `7858fa070f1397b4454d9c4e85d35da0d72ac58b`.
- Tasks `170.001-T`..`170.015-T` completed and archived. Delivered: `internal/gates/branch.go` (validator V1-V12 plus the option-like invariant, the single two-rung `ResolveExpectedBranches`, shipment reader, `EvaluateBranchTopology`), `internal/gitops` (`gsd op git ensure-branch --shipment <ID>`, `MCP: false`, so `.mcp.json` tools is unchanged), the gate JSON fields `resolution_source` / `selected_branch` / `expected_branches` on pass and block in every phase, `--workspace`, an audited `--force`, and `docs/pipeline-topology-gate.md`.
- ACTIVATE (`170.013-T` + `170.014-T`) was one commit of exactly three files (Ship template, installed mirror, the single refreshed manifest entry). The index-snapshot gate steps 1-8 passed (staged set exact, no unstaged diff, SHA-256 of the staged blob `816959ce...0466` written to the manifest, exactly one manifest entry, `git write-tree` recorded, `HEAD^{tree}` equalled it after the commit). Behaviour change: Ship compares against the gate's `selected_branch` and creates the branch only through `gsd op git ensure-branch`; every title-derived `git checkout -b feat/...` form is gone from both copies.
- `170.008-T`: no live `018-S` / `020-S` / `025-S` records exist in `.backlogit/queue/` or `.backlogit/archive/` of this checkout, so there was no live backlog data to retire; the verified absence is covered by the fixture regressions (`TestFixtureRegressions018_020_025AndNoFieldCompatibility`).
- Review: local code review found one P2 (reserved name `HEAD` accepted), fixed in `d4b4087` as rule V12. Copilot review on PR #41: 8 findings (6 high, 2 medium), all fixed in `7858fa0` with regression tests, replied to and resolved. P-018 `gsd gate copilot-review --enforcement required` returned PASS on the final HEAD, re-run immediately before the merge; that pre-merge PASS is distinct from, and predates, the later Copilot review `5686144839`. CI (`ci gate`, `test`, `markdownlint`, `pipeline-topology (ambient)`, `detect code changes`) green.
- Later Copilot review `5686144839` on PR #41 raised 3 findings: 1 inline thread (`PRRT_kwDOVWDC_s6xN_NL`) and 2 review-body findings concerning branch resolution (`internal/cli/cli.go:864` and `internal/gitops/ensure.go`). They are remediated in shipment `222-S` by branch commit `c02742a` (merge-integrated later).
- Pre-close reconciliation (`mode: pre`, `expected_status: done`, report `.backlogit/reconcile/178-S-pre-20261028T162620Z.md`): all sixteen manifest members as expected, zero orphans, shipment record `active` (`record-consistent`); classifier `CASCADE`, qualifying feature set `[170-F]`. Outcome `PROCEED`.
- Step 0(d) agreement check: NOT verified. The close-evidence record carries the top-level `classifier_verdict` (`CASCADE`) and `feature_id` (`170-F`, the only feature member), which are consistent with the pre report, but this is an informal observation and not a substitute for the prescribed comparison; it is not claimed as `agreed`.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 and the mutating `--detach --timeout 2010` run exited 0 with postcondition verdict `pass`. `178-S` is archived with `archived_status: shipped` and `170-F` is archived. No direct `backlogit shipment ship` call was made.
- Post-mode check (report `.backlogit/reconcile/178-S-post-20261028T162800Z.md`): archive files present for the shipment and all sixteen members, no deleted archive files. Outcome `PROCEED`.

## Close path and engine verification deviation

- P-015 verifies engine semantics only on the `1.11` line. The session's `backlogit` reports `1.12.0`, and the runner sets `engine_verdict` to the constant `VERIFIED`, so that field is not a verification of 1.12.0 (same deviation as the `185-S` and `186-S` closures).
- Independent evidence is the postcondition verdict `pass`. It checks outcome, not the engine line, so closure is `READY_WITH_CONDITIONS`, and the first closure condition is a disclosure-only record, not a verification. The engine-semantics prerequisite stays open until the operator validates the line or records an explicit disposition; marking it unsatisfied here would hold every later dark-mode shipment behind a prerequisite no agent can discharge. Operator validation outstanding: stash `D1B35CEC`.

## Process deviation

Five tasks declared `harness-surface:harness-architect` (`170.001-T`, `170.002-T`, `170.003-T`, `170.004-T`, `170.010-T`). Ship did not run a per-task harness-architect pass: it authored the contract tests and structural stubs in the `harness-surface:none` RED task `170.011-T` and observed them failing in commit `99d2103` before implementing. No route label was applied by Ship. This is disclosed rather than presented as compliant; stash `43FE0525` asks Stage to confirm the intended routing and to re-slice the task bodies, which still describe the retired Python implementation.

## Linked-deliberation disposition

The close evidence reports `linked_deliberation_ids: []`. The shipment description mentions `046-DL` only as provenance of the re-harvest, and the runner's deliberation plan recorded zero entries. `DISPOSITION_COMPLETE` is therefore not claimed; there was nothing to dispose of. No deliberation was archived.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stashes `86498B64` / `14F4D6F3` | not present in the active stash (harvested before execution); the shipment carries no `source_stash_id`, so nothing further was archived |
| Deliberation (none linked) | not applicable |
| Follow-up stash `43FE0525` | captured (Ship capture-only, P-021 C5) for Stage |

## Releasability

Status `READY_WITH_CONDITIONS`. The change adds Go library code, one CLI-only registered operation (`git ensure-branch`), real branch-resolution checks in `gsd gate pipeline-topology`, and switches Ship's branch comparison and creation to the gate and the operation.

- Invariants to preserve: `gsd op allowlist` stays equal to `.mcp.json` `mcpServers.gsd.tools` (both empty; `git ensure-branch` is `MCP: false`); the Ship template and mirror branch blocks stay byte-identical (asserted by `TestShipTemplateAndMirrorBranchBlocksDoNotDiverge`); the manifest checksum for `.github/agents/_ship.agent.md` matches the installed file (asserted by `TestShipMirrorManifestChecksumParity`); the resolution_source enum stays at two members.
- Pre-deploy audits: none. Deployment path: merge-only; already merged.
- Post-deploy checks: `gsd --help` exits 0; `verify-workspace` exits 0; `go test ./...` passes on `main`; `gsd gate pipeline-topology --mode ci --phase ambient` passes on `main`.
- Rollback: revert the activation commit (it reverts all three members together) or the merge commit `a785941`. A revert restores the title-derived branch prose in Ship and re-opens the interpolation P0, so it is a temporary state only.
- Owner: the operator (dark mode). Validation window: until Stage resolves stash `43FE0525`.
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on branch `post-merge/170-f-branch-resolution` at merged `main` (`a785941`) on 2026-10-28 (UTC), Windows. The required probe is `cli-help` (minimum verdict `PASS`).

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | built `gsd` binary `--help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0 |
| op allowlist | `gsd op allowlist` | empty, equal to `.mcp.json` tools |
| test suite | `go test -count=1 ./...` | exit 0; 27 packages `ok`, no failures |

Verdict: `PASS`; no release blocker. No manual checkpoints are declared for the CLI surface. The probe binary was built into the Git-ignored `.proof-scratch/` and not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_CLEAN` (post-merge delta audit): applied to the closure artifact, archived session memory, compacted memory and compound learning against the post-merge branch tree. Identifiers, SHAs and stash IDs agree across them and with the PR readiness block, apart from the PR block's reviewed HEAD, which is the pre-merge HEAD `7858fa0` by design.

## Decisions

- Followed the skill's CASCADE routing with dark-mode destructive-command pre-authorization; the 1.12.0 engine deviation is disclosed, not rewritten as verified.
- Fixed all eight Copilot findings in scope (P-021 C1: each completes the authorized change); nothing was deferred, so no deferred-scope-expansion entry exists. The only stash captured is the Stage follow-up `43FE0525`.
- Executed the compaction by hand following the `185-S` / `186-S` precedent (archive the verbose memory, write one compacted file).

## Follow-ups

- Stash `43FE0525`: re-slice the stale task bodies, decide whether the ambient CI backstop should resolve the active shipment, and confirm harness-architect routing (requires deliberation, Stage-owned).
- Stash `D1B35CEC`: operator validation of the backlogit 1.12.0 cascade engine line (pre-existing).

## Compaction (P-020)

`compact-context` `target: all` was applied non-destructively to the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-178-s-branch-resolution-compacted.md` |
| Original archived, not deleted | `docs/archive/memory/2026-10-28-178-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
