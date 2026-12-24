---
title: "Hermetic Git binding fixtures"
description: "Resolve 6077299B without relaxing canonical workspace-contained temporary storage."
doc_type: decision
topic: "Git discovery in branch-binding regression fixtures"
depth: standard
decision_status: decided
promoted_to: plan
date: "2026-12-21"
source_stash_id: "6077299B"
source_deliberation_id: "048-DL"
linked_artifacts:
  - docs/plans/2026-12-21-hermetic-git-binding-fixtures-plan.md
tags:
  - git-discovery
  - workspace-containment
---

# Hermetic Git Binding Fixtures

## Problem Frame

The operator selected high-priority bug `6077299B`, a deferred contract gap
from shipment `259-S` and PR #147, for reviewed Stage planning and shipment
assembly only. PR #148 captured the follow-up. The old shipment's hosted-CI
P-014 exception is not authority for this work.

Backlogit deliberation `048-DL` links this decision to the selected stash.

The canonical host runner deliberately places temporary storage inside the
workspace. The binding regression assumes `t.TempDir()` has no repository
ancestor. These are incompatible assumptions, not proof that containment
should be relaxed. Success means location-independent fixtures, unchanged
production ancestor discovery, real Git failure assertions, and green local
canonical verification by Ship without that waiver.

Bounded decisions are made under the operator's explicit direction to proceed.
No new sandbox, retention, configuration, public API, or runner policy is selected.

## Research Findings

| Evidence | Definition and consequence |
| --- | --- |
| `internal/workflow/test_lanes.go:1139-1162` | `workflowNativeGuestRunner.Exec` resolves, creates and revalidates `.gsd/runtime/tmp`, then replaces TEMP/TMP/TMPDIR/GOTMPDIR assignments before `ExecFixedArgv`. Retain this behavior. |
| `internal/gates/branch_binding_test.go:240-266` | The combined broken/plain regression uses two unqualified `t.TempDir()` roots. The plain case expects `BindCreated`; the broken case must fail without publishing a binding. |
| `internal/gates/branch_binding.go:152-229` | `BindShipmentBranch` validates shipment/branch state, checks ignoring, and only then prepares and writes the binding. `requireBindingIgnored` runs real Git when a candidate exists and propagates non-ignore failures. |
| `internal/gates/branch_binding.go:232-253` | `insideGitCandidate(workspace string) (bool, error)` walks `.git` entries through filesystem ancestors. A caller's Git ceiling does not constrain this walk. |
| `internal/gates/branch.go:237-257` | `SanitizedGitEnv` removes ambient Git redirection and discovery variables, including `GIT_CEILING_DIRECTORIES`. Do not weaken this sanitizer. |
| `internal/gates/branch_test.go:15-35` | Existing hermetic Git helpers provide isolated config and test identities, but callers must assert native exit codes; they do not establish a filesystem discovery boundary. |
| `docs/closure/259-S-251-F-closure.md` | Records the deterministic local failure, hosted success, containment, and shipment-specific exception; it is provenance, not a green local receipt. |

Engram CLI binding failed to reach Ready. Indexed retrieval and impact
analysis are explicitly degraded; exact-path reads and narrow reference
searches supplied this evidence. The binding helper's only source caller is
the exported binding function; the candidate helper's only caller is the
ignore precondition. No shared Git sanitizer or runner change is necessary.
KBDB is disabled. No external research or test execution was performed.

Prior learnings:

- `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md`
  explains the ancestor-discovery trap. Its historical Python ceiling recipe
  does not cover this Go filesystem walker; apply the principle, not the recipe.
- `docs/compound/2026-10-16-closure-stash-already-archived-and-fixtures-must-model-real-events.md`
  requires fixtures to reflect real tool behavior and warns that raw stash
  harvest can archive too early. Create the hierarchy explicitly and archive
  only after verified assembly.
- `docs/compound/2026-08-18-stage-agent-checkpoint-index-sync-ordering-self-contradiction.md`
  requires checkpoint creation/resolution before final index sync.

## Options Evaluated

### Option A: Ambient Git ceiling only

Set `GIT_CEILING_DIRECTORIES` in the test environment. Low effort, but neither
the filesystem walker nor sanitized Git command honors it. Changing the
sanitizer would create an environment-controlled bypass of the ignore check.
Reject.

### Option B: Fixture-scoped discovery at a private per-call seam

Keep the exported API's existing ancestor probe. Extract its unchanged binding
worker with an explicit private candidate-probe dependency, forwarding
`insideGitCandidate` from the public wrapper. Tests supply a fixture-root
probe that inspects the actual local `.git` entry and returns real filesystem
errors. Only candidate discovery is bounded; when a candidate exists, the
same real Git command and failure path run.

Use an explicitly initialized ancestor repository inside temporary storage,
plain and malformed children, and public-wrapper regressions proving that
unignored ancestor repositories are still rejected. This has a small
production refactoring cost but preserves the public contract, uses no global
hook or fake Git executable, and does not change runner policy.

### Option C: Change runtime temp placement or create a general sandbox

Outside-workspace temp violates containment. A contained configurable runner
sandbox with retention and garbage collection would be a wider policy project
already owned by `7E21051A`. Neither is necessary for this fixture contract.
Reject for this shipment.

## Trade-off Comparison

| Criterion | A: ambient ceiling | B: private fixture seam | C: runner/sandbox |
| --- | --- | --- | --- |
| Fixes filesystem discovery assumption | no | yes | location workaround only |
| Preserves public ancestor ignore checks | not if sanitizer is relaxed | yes, explicitly tested | uncertain |
| Workspace containment | retained | retained | lost outside workspace |
| Effort | low but ineffective | S / medium | broad |
| Scope fit | poor | selected | poor |

## Decision

D1: Select B. Do not modify `workflowNativeGuestRunner`, shared Git environment
sanitization, CLI/config/schema/template surfaces, or retention policy.

D2: The exported `BindShipmentBranch` always supplies the existing real
ancestor probe. A private per-call probe is a testability seam, not a user
option. No mutable global, nil-success fallback, exported bypass, or fake Git.

D3: Fixtures use an explicit repository ancestor created within temporary
storage and a local-root probe for the deliberately no-repository world.
Assert that this world has no local `.git`, while the public default sees
its repository ancestor. Preserve real malformed-Git failures, no binding
publication on failure, and idempotent `BindCreated`/`BindUnchanged` success.

D4: Ship verifies the focused tests with all four temp variables set to an
existing ignored in-workspace directory, then runs the canonical Windows/local
and hosted Linux gates. Do not manufacture an outside-repository OS-temp run,
skip the regression, weaken failure assertions, accept retries as correctness,
or carry forward the previous P-014 waiver.

## Rejected Alternatives

Do not globally stop production discovery at the workspace root: nested
workspaces must still respect ancestor repository ignore rules. Do not use
a mocked successful Git command to represent no repository: that exercises
the ignored-repository branch instead of the non-repository branch.

## Unresolved Questions

None blocks this bounded plan. Ship may choose the private helper name and
minimal argument plumbing while preserving D1-D4. If evidence requires a
runner or public-contract change, halt for renewed Stage deliberation rather
than expanding this task.

## Risks and Mitigations

An injection seam could accidentally bypass production checks. Require public
wrapper tests under an unignored ancestor, real Git failure diagnostics, and
mutation checks that prove these assertions fail when the seam or error path
is broken. Keep the implementation to the binding source and paired test.

Related `7E21051A` and
`docs/product-specs/2026-12-18-single-branch-workspaces-and-spike-sandbox-requirements.md`
own single-branch/spike sandbox exclusions and seven-day retention. This task
neither implements nor assumes those deferred requirements. `33FF1749`
(`allowed_files` migration) and `21CEFF44` (writer newlines) remain unselected.
