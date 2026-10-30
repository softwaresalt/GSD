---
shipment_id: "227-S"
feature_id: "220-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "7340aee39861f6547f0370df78a5371c8fa97525"
close_path: "cascade"
close_evidence: "docs/closure/evidence/227-S-220-F-close-evidence.json"
conditions: []
---

# Post-Merge Closure: 227-S / 220-F

CAP-1: closure-condition lifecycle (validator, corpus linter, open-condition scanner, `pre_claim` predecessor-closure gate) and core `gsd` Ship/Orchestrator/Stage/reconcile/policy/operational-closure template and mirror alignment.

## Summary

- Feature PR #59 merged to `main` as `7340aee39861f6547f0370df78a5371c8fa97525` (merge commit, two parents verified: `5964858` and `1de4218`); reviewed HEAD `1de4218398b79053b3686ed32196fc9f465e25f0`, last code-affecting HEAD `1de4218398b79053b3686ed32196fc9f465e25f0`.
- Tasks `220.001-T`..`220.005-T` completed and archived. Per-task commits: `ebdfa4f` (`ValidateClosureConditions`, `LintClosureConditionsInDir`, `ScanOpenClosureConditions`, `EvaluatePredecessorClosureComplete` with token `PREDECESSOR_CLOSURE_INCOMPLETE`, `gsd gate pipeline-topology --phase pre_claim` `backlog_state` check, tightened `ClosureArtifactComplete`, `170-S` `RA-2` normalization; `harness-ready` with RED observed before GREEN), `cd3143b` (operational-closure skill), `cdf493d` (shipment-reconcile skill and workflow-policies), `c96dee6` (Ship agent), `b12e2b0` (Orchestrator Step 0 `2c` and Stage predecessor check, step 4a).
- Local review: Correctness Reviewer (one P1 fixed: a `READY` closure carrying an open condition counted as complete) and Template Integrity Reviewer; in-scope findings fixed in `ec7c6ce`. Copilot review on PR #59: round 1 (4 inline threads: configured `DOCS_CLOSURE`, non-list `conditions`, real RFC 3339 `due_utc`, idempotent closure-condition task) fixed in `26d5128`; round 2 (relative workspace) fixed in `98f974e`; round 3 (3 review-body findings: malformed `backlog_item_id`, task predecessors in Orchestrator eligibility, dot-prefixed docs roots) fixed in `1de4218` with marker `Copilot-Review-Body-Disposition: 5709938102`. Every thread was resolved via GraphQL. Disclosure: the four round-1 replies were initially posted with a malformed body (an accidental PowerShell object string instead of the explanation); Copilot flagged it on closure PR #60, and the four reply comments were then edited in place to the intended text naming `26d5128` (four accidental duplicate repair posts were edited to a one-line "superseded" note), so the audit trail is now accurate. `gsd gate copilot-review 59 --repo softwaresalt/GSD --enforcement auto` returned PASS on `1de4218` (0 unresolved, 8 resolved) immediately before merge; CI was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/227-S-pre-20261030T085500Z.md`; the filename timestamp is nominal, not an observation time; contemporaneous evidence is the pre-close record in `docs/closure/evidence/227-S-220-F-close-evidence.json`): classifier `CASCADE`, qualifying features `[220-F]`. Step 0(d) agreement check: `agreed` (the evidence record's `pre_close.classifier_verdict: CASCADE`, `pre_close.qualifying_feature_ids: [220-F]` and `selected_close_path: cascade` match the Pre-Mode report).
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 (engine `VERIFIED`); the mutating `--detach` run exited 0, postcondition `pass`, `mutation_state: completed`. `227-S` is archived with `archived_status: shipped`; `220-F` and tasks archived. No direct `backlogit shipment ship` call was made by Ship.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` with an empty set (the source deliberation is a `docs/decisions/` document, not a backlog deliberation record). `mode: post` returned `PROCEED` (`.backlogit/reconcile/227-S-post-20261030T090000Z.md`; nominal filename timestamp).

## Close path and verification gaps

- **Engine line (contemporaneous)**: `pre_close.engine_semantics` records the contemporaneous CLI probe and `engine_verdict: VERIFIED`; the pre-invocation re-probe matched.
- **Closure-condition governance**: no open (`satisfied: false`) closure condition remains for this shipment, so no `closure-condition` tracking task or successor `blocks` edge was needed (`conditions: []`). The new `pre_claim` predecessor check evaluated `228-S` against this shipment with `PASS` (`backlog_state: no incomplete predecessor closure`) before the closure artifact existed (no closure artifact is not a blocker) and is expected to pass once this artifact lands (`READY`, `compaction_status: done`, empty `conditions`).
- **Lock handling (disclosed, not a condition)**: the single-writer lock token was held in memory by one supervising command that released it immediately after the mutating run, before the post-close phase, rather than at Post-Mode step 6; no other writer was active.
- **Workspace binary**: the root `gsd.exe` is held open by running MCP servers and is stale (v1.6.0, before this shipment); verification used a temporary rebuilt binary under the Git-ignored `.proof-scratch/`, deleted afterward. Rebuild the root binary when the MCP servers restart.

## Releasability

Status `READY` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The change adds Go behavior in `internal/gates` and `internal/cli` (`pipeline-topology` `pre_claim`), plus skill, policy, agent template, mirror, closure-frontmatter and manifest text.

- Invariants to preserve: a predecessor shipment whose closure artifact is incomplete (open or malformed condition, non-list `conditions`, non-real or unquoted `due_utc`, unreadable or symlinked file, unrecognized candidate name), or whose condition `backlog_item_id` task is non-terminal, blocks `pre_claim` with `PREDECESSOR_CLOSURE_INCOMPLETE`; the closure directory is resolved from `.gsd/config.yaml` (`docs.root` + `docs.subdirectories.closure`) and an invalid configuration fails closed; manifest checksums match installed mirrors.
- Monitoring plan: CI on `main` (`test`, `markdownlint`, `pipeline-topology`); `gsd gate pipeline-topology --phase pre_claim` on every next shipment; `gsd verify-workspace`; `gsd gate copilot-review` on every subsequent PR. Rollback trigger: a false `PREDECESSOR_CLOSURE_INCOMPLETE` on a complete predecessor, or a missed block on an incomplete one. Rollback procedure: `git revert -m 1 7340aee39861f6547f0370df78a5371c8fa97525` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: until the next shipment's `pre_claim` run (`228-S`). Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/220-f-closure-condition-lifecycle-and-template-alignment` at merged `main` (`7340aee`) on 2026-10-30 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, warnings 0 |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 19 valid records, no blocking records (before this session's closure checkpoint was created and resolved) |
| vet | `go vet ./...` | exit 0 |
| test suite | `go test -count=1 ./...` | every package `ok` before the last task commit; CI `test` job green on `1de4218` |
| `pre_claim` live probe | `gsd gate pipeline-topology --mode agent --shipment 228-S --phase pre_claim --json` | `backlog_state` pass (no incomplete predecessor closure) |
| copilot-review gate | `gsd gate copilot-review 59 --repo softwaresalt/GSD --enforcement auto` | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch material lives under the Git-ignored `.proof-scratch/` and is not committed.

## Documentation audit

Feature audit outcome `AUDIT_FOLLOWUPS` (Template Integrity Reviewer branch-tree reading of the six template/mirror pairs). In-scope findings fixed in `ec7c6ce` and the Copilot rounds; out-of-scope findings deferred as `C93F194B` and `0F2780DA`.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `custom_fields.source_stash_id` on 220-F / 227-S | not set; the fifteen consumed stash entries were already archived by Stage harvest, so there is no entry to retire |
| `custom_fields.source_deliberation_id` / `linked_deliberation_disposition` | empty set (`DISPOSITION_COMPLETE`); the source deliberation is `docs/decisions/2026-10-30-closure-condition-lifecycle-and-template-alignment-deliberation.md` |

## Decisions

- Followed the skill's CASCADE routing under dark-mode destructive-command pre-authorization (`gsd shipment cascade-close` for `227-S` named in the activation contract); the mutating run used `--detach` (in-process in the current Go implementation).
- Did not introduce the plan's `{{OP_ADD_DEPENDENCY_MCP}}` template variable (not in the install-harness vocabulary; it would leave an unresolved placeholder in other installs): the templates carry the literal `backlogit_add_dependency`; captured as `C93F194B`.
- Placed the Stage predecessor open-condition check as step 4a (existing tests treat the text before step 6 as the size-composition block).
- Fixed same-contract-surface Copilot findings directly as completions (P-021 C1); captured everything else before disposition; did not edit stash entries after the single write. Lesson: build review-reply bodies in a plain string variable before passing them to `gh api -f body=...` (an indexed or property expression is not expanded inside a native-command argument).

## Follow-ups

- Stash `C93F194B` (template/mirror step-reference and numbering drift, `OP_ADD_DEPENDENCY_MCP` vocabulary) and `0F2780DA` (Go gate hardening, `ClosurePredicateRequirementDoc` update, terminal statuses, test breadth). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-30-227-s-closure-condition-lifecycle-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-30-stage-227-s-closure-condition-lifecycle-and-template-alignment.md`, `docs/archive/memory/2026-10-30-227-s-ship-closure.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
