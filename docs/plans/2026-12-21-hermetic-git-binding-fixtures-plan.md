---
plan_id: hermetic-git-binding-fixtures
revision: 2
plan_revision: 2
plan_path: docs/plans/2026-12-21-hermetic-git-binding-fixtures-plan.md
title: "Make Git binding fixtures location-independent"
description: "Preserve branch-binding checks while isolating no-repository fixtures from ambient Git ancestors."
doc_type: plan
status: planned
source: docs/decisions/2026-12-21-hermetic-git-binding-fixtures-deliberation.md
source_stash_id: "6077299B"
source_deliberation_id: "048-DL"
feature_id: "252-F"
shipment_id: "260-S"
depends_on_shipments:
  - "259-S"
created_at: "2026-12-21T00:51:30Z"
workflow_pr_mode: combined
enforce_session_per_shipment: true
implementation_branch: feat/hermetic-git-binding-fixtures
requires_plan_hardening: "yes"
plan_hardening_status: hardened
verification_cadence: per_task_full
skip_plan: false
skip_review: false
force_harvest_no_gates: false
owned_paths:
  - internal/gates/branch_binding.go
  - internal/gates/branch_binding_test.go
review_manifest: docs/reviews/hermetic-git-binding-fixtures-plan-review.md
source_history:
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/hermetic-git-binding-fixtures-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/hermetic-git-binding-fixtures-plan-review.md"
---

# Make Git Binding Fixtures Location-Independent

## Problem Frame

Selected high-priority bug `6077299B` follows the completed `259-S` canary.
The canonical host runner contains temporary storage inside the workspace.
The binding test incorrectly infers no repository from the physical location
of `t.TempDir()`. The product walks filesystem ancestors and sanitizes ambient
Git ceilings; changing only test environment variables cannot fix the contract.

The deliberation selects fixture-scoped candidate discovery through a private
per-call worker seam. Preserve the public API and its ancestor-aware ignore
precondition, and continue to execute real Git for candidate repositories.
No production runner change is selected.

## Requirements Trace

| ID | Requirement | U1 objective acceptance check |
| --- | --- | --- |
| AC1 | Plain fixture succeeds independently of physical temporary location | Explicit repository ancestor plus local-root no-repository probe; assert no local `.git`, ancestor candidate true, `BindCreated`, readable binding and identical rebind `BindUnchanged` |
| AC2 | Broken Git is not ignored and publishes nothing | Malformed local `.git`, real Git diagnostic/nonzero result, binding error and no binding record/directory |
| AC3 | Public default still discovers ancestors | Uninitialized child of an explicit real repository is refused without an ignore rule, including with misleading ambient Git ceiling; with `.gsd/gates/` ignored in that ancestor it succeeds |
| AC4 | Probe/command failures propagate before writes | Inject one sentinel probe error and require `errors.Is`; retain real Git execution failure and no-output-state assertions |
| AC5 | Canonical containment and compatibility remain intact | Focused, whole gates package, canonical local verification and hosted Linux CI pass with no waiver; existing binding validation, containment, idempotence and sanitizer tests remain green |

## Implementation Units

### U1 (252.001-T): Isolate binding fixtures without changing production discovery

- **Domain**: Go branch binding and exact-stem colocated regression tests.
- **Wave**: 1.
- **Depends on**: none.
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first with a compiling harness seam.
- **Size**: S, 90-120 minutes; never above the two-hour ceiling.
- **Complexity**: medium, assessed independently from effort because filesystem
  ancestry and real Git behavior must both remain protected.
- **Harness declaration**: `harness-surface:harness-architect`; the production
  file takes precedence. Stage assigns no harness route labels.

#### File Budget

- `internal/gates/branch_binding.go`
- `internal/gates/branch_binding_test.go`

One production passenger and its exact-stem paired test luggage. This is the
exclusive allowlist in the current Ship parser's bullet representation, not
the deferred `custom_fields.allowed_files` migration. No template, mirror,
schema, shared runner, config, additional helper file or dependency is allowed.

#### Changes

1. Use the existing binding validation, containment and ignore tests as
   characterization. Construct one explicitly initialized ancestor Git
   repository under `t.TempDir()`, with plain and malformed child workspaces.
   Check every `git init`/commit helper exit; avoid global `chdir`, process-global
   hooks, parallel environment mutation and user Git configuration.
2. Introduce a minimal private worker seam of the form
   `bindShipmentBranch(workspace, shipmentID, branch string, candidate func(string) (bool, error)) (BindOutcome, error)`.
   The public `BindShipmentBranch(workspace, shipmentID, branch string)` must
   always forward `insideGitCandidate`, not a local-only probe. Pass that
   dependency only to the existing ignore precondition; keep shipment/branch
   validation, prepare/write ordering and outcomes unchanged. No exported
   injection option, mutable global, nil-success fallback or interface hierarchy.
3. Build the harness with a compiling scaffold that initially delegates to the
   current ancestor probe even when a fixture probe is supplied. The nested
   plain fixture must then fail its success assertion. This is genuine
   `saw_red`, not a missing-symbol/compiler failure, fake receipt or skipped test.
   Ship owns scaffolding, test execution and receipts; Stage creates none.
4. Implement dependency forwarding. In the fixture only, use a local-root
   candidate probe based on actual `os.Lstat(filepath.Join(root, ".git"))`:
   absence means no candidate, an existing entry means candidate, other errors
   propagate. This is the explicit no-repository fixture world. Do not mock
   `git check-ignore`; malformed candidates still run that real command.
5. Strengthen the existing combined regression rather than deleting its
   failure assertions. Plain fixtures assert created/unchanged outcomes and
   binding content. Broken fixtures assert Git failure diagnostic and no record
   or newly prepared binding directory. Add a sentinel candidate error check
   with `errors.Is` and no publication.
6. Add a public-wrapper nested-repository case without the injected probe:
   missing ancestor ignore rule must fail, an effective ancestor ignore rule
   must succeed, and a misleading ambient ceiling must not bypass the default.
   Verify the same real candidate probe detects the explicit ancestor. This
   prevents fixture injection from silently changing the exported contract.

#### Verification

Four focused scenarios: plain scoped fixture; broken candidate; public ancestor
ignore behavior; sentinel probe failure. Reuse existing cases and subtests.
Assertions must fail if the worker ignores the fixture dependency, the public
wrapper switches to a local-only probe, or an error becomes success. Ship
performs bounded mutation checks and restores only its own changes without
history rewriting; never persist mutants or use them as acceptance receipts.

Ship creates an existing ignored `.gsd/runtime/tmp` inside this physical
workspace and pins TEMP/TMP/TMPDIR/GOTMPDIR in the same process as each test.
The focused commands below are not executed by Stage:

```text
go test -count=1 ./internal/gates -run '^TestBindShipmentBranchPropagatesGitFailuresAndAllowsNoRepository$'
go test -count=1 ./internal/gates -run '^TestBindShipmentBranch'
go test -count=1 ./internal/gates
```

Record `saw_red` before implementation and `green_after_red` afterward.
The first command must pass with temporary storage physically below a Git
repository, and the explicit nested fixture must pass regardless of host
OS-temp layout. "Outside" is outside the fixture's discovery boundary, never
an agent-created directory outside the physical workspace.

Ship retains all required harness, build, lint, selective-regression,
task-finish, local pre-PR and CI gates. After scoped checks, run canonical
`gsd ship verify --shipment <actual-id>` on Windows/local and normal hosted
Linux CI at the code-affecting HEAD. No P-014 waiver, regression skip or retry
is acceptance for this contract. Unrelated failures remain failures requiring
explicit disposition; do not broaden this task to fix them.

## Dependency Graph

One covering feature, one executable task, one wave, no subtasks or artificial
task edges. Create the feature first and add it to the shipment before its task.
Only IDs actually returned by this harvest may enter the shipment.
Shipment `260-S` contains exactly `252-F` and `252.001-T`. Its explicit
`blocks` predecessor is completed canary `259-S`, the origin of this gap and
the existing code on starting main. This records already-satisfied provenance
sequencing for the multi-shipment admission contract, not an artificial task
edge or a dependency on unrelated queued work. Both predecessor closure
conditions are satisfied; no unresolved condition item requires an extra edge.
No `dag-root` label or exception is used.

## Decisions and Rationale

D1-D4 from the deliberation are binding. The private per-call dependency is
needed because ambient Git ceilings cannot isolate the filesystem walk.
The production wrapper supplies the original probe, so no user-visible
behavior or sanitizer policy changes. Scope is one cohesive source/test unit,
not a runner-retention project or a public discovery-boundary feature.

## Risks and Caveats

Testing only the injected worker could hide a changed public default; AC3
explicitly covers the exported wrapper. Treat a corrupt local `.git` as a
candidate and run real Git so it fails rather than resembling plain storage.
All Git setup commands must check native exits. No fixture may depend on
external temp, global Git config, symlink privileges or process-global state.

If a nil dependency is possible, reject it explicitly; never silently succeed.
Prefer making it impossible by keeping the private seam's callers explicit.
If evidence demands a runner/public-contract change, stop for Stage re-planning.
`7E21051A`, `33FF1749`, `21CEFF44` and other canary follow-ups stay unselected.

## Plan Hardening Signals

| Signal | Present | Reason |
| --- | --- | --- |
| Public API/schema/contract change | no | Private extraction only; public ancestor checks unchanged |
| Security/auth/permission-sensitive behavior | yes | Ignore-before-write and workspace containment must not be bypassed |
| Migration/destructive/irreversible action | no | No data or configuration transition |
| External integration/operator checkpoint | yes | Real local Git and future Ship merge authority |
| High runtime/rollout/rollback risk | no | Single private binding path, unchanged runner policy |

Requires plan hardening: yes.

## Plan Hardening

Freeze scope to the two budgeted Go paths. Apply the installed plan-harden
protocol directly: retain existing sanitizer, candidate errors, real Git
diagnostics, no publication before validation, containment and idempotence.
Consult the three compound learnings in the source decision.

| ProposedAction | ActionRisk | ActionResult |
| --- | --- | --- |
| summary: extract a private candidate seam and isolate the fixtures; targets: the two File Budget paths; change_kind: local edit; rollback: Ship reverses only its scoped edits; approval_required: false for ordinary scoped Ship implementation | moderate | planned |
| summary: publish the eventual combined release; targets: future shipment PR; change_kind: rollout; rollback: operator-approved merge-commit revert; approval_required: true under applicable Ship merge authority | moderate | planned |

No destructive action or runner policy exception is authorized.
The local CLI and atomic review recorder are available. Engram binding is
degraded and KBDB is disabled. The installed impl-plan protocol is read directly
because the skill dispatcher omits it. This is tooling degradation, not a
planning/review/admission bypass.

Reviewer capabilities must be declared before review. Cover every selected
persona and record literal `dispatch_mode:` and `decision:` markers. Preserve
the one full pass plus at most one targeted delta pass budget.

## Runtime Verification and Closure

No new runtime surface is exposed. The observable binding contract stays
unchanged; runtime proof uses real nested Git fixtures and the existing
canonical Ship verification rather than a fake runner success.

Healthy: scoped plain fixture succeeds, public unignored ancestor fails,
corrupt Git/probe errors fail before publication, containment stays intact,
and both canonical local and hosted lanes are green at the same code revision.
Failure: ambient layout changes the result, public checks are weakened,
diagnostics disappear, any failure writes a binding, or temp escapes the workspace.

Owner: Ship/operator. Validation window: focused/package checks, local
canonical gates, combined PR CI, P-014/P-018 readiness, merge and first main CI.
Before merge, rollback only Ship's scoped edits; after merge, require an
approved P-009 merge-commit revert. Ship writes the shipment-specific in-branch
closure with exact observed receipts and remaining failures. Stage writes
neither closure nor PR assessments.

## Workflow and Stage Gate Sequencing

`workflow.pr_mode: combined` and `74AF1E14`: one semantic selected branch
`feat/hermetic-git-binding-fixtures`, one fresh Ship session, one Draft PR,
in-branch closure, `gh pr ready`, one P-009 merge commit. No unattended pipeline.
Stage stops at the verified shipment handoff without implementation, build,
test, lint, claim, close, push, PR creation or merge.

Review scope first, then admit the manifest before parent-first harvest.
Do not invoke task-ID-dependent cadence validation on invented pre-harvest IDs.
After allocation, bind the actual IDs, attest the concrete graph in a bounded
metadata delta, commit its authority, and validate cadence and the assembled
shipment against that committed authority. Numeric binding never expands scope.

The first concrete topology preflight reported `UNSEQUENCED_SHIPMENT` and
the uncommitted manifest condition. Revision 2 binds the actual harvested IDs
and the verified completed origin predecessor before final admission. This is
the single bounded metadata delta after the full revision-1 scope review;
the implementation, acceptance checks, budget and estimates are unchanged.

## Plan Review

dispatch_mode: single-agent-declared-degradation
decision: PASS

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/hermetic-git-binding-fixtures-plan-review.md`.
