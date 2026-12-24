---
title: "Cooperative native-producer evidence for workflow operational deltas"
description: "Operator-accepted Option A that supersedes the host-authenticated invoker requirement (D10) of the prior operational-budget decision."
topic: "Workflow operational evidence without invoker authentication"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
decided_at_utc: "2026-12-21T05:30:00Z"
supersedes_decision: "docs/decisions/2026-12-21-workflow-operational-budgets-deliberation.md"
supersedes_plan: "docs/plans/2026-12-21-workflow-operational-budgets-plan.md"
supersedes_review: "docs/reviews/workflow-operational-budgets-plan-review.md"
source_stash_id: "5C59FB86"
linked_artifacts:
  - "docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md"
  - "docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md"
tags:
  - "workflow-budget"
  - "task-finish"
  - "260-S"
  - "option-a"
---

# Cooperative Native-Producer Evidence for Workflow Operational Deltas

## Why This Record Exists

(Superseding record; authored under the operator's explicit Option A acceptance.)

The prior decision `docs/decisions/2026-12-21-workflow-operational-budgets-deliberation.md`
chose a design whose requirement D10 demanded a host-authenticated actor context
that distinguishes a controller invocation from a delegated leaf. The prior plan
(`workflow-operational-budgets`, revision 3) failed its second and final review
pass with 0 P0 and 3 P1 findings, and the recorder caps a plan lineage at two
attempts (`internal/review/reviewrecord.go:64-73`). That plan, its manifest and
the prior decision are **immutable audit history**. They are preserved
byte-for-byte and are not edited, renamed, copied or re-reviewed.

Operator Option A is a material change to the contract. It is not a cosmetic
restatement, so it opens a new plan lineage with its own review budget.

## Evidence That Invalidated D10

Verified against current source (read-only):

* `internal/workflow/workspace.go:37-50` accepts the caller-supplied
  `--session-id` / `GSD_SESSION_ID` and skips verification entirely when
  `SessionEnforcement` is false.
* `internal/session/lease.go:440-455` (`Verify`) and `:670-686`
  (`verifiedLease`) only compare the supplied session id to the active lease.
  They authenticate no invoker and cannot tell a controller from a delegated
  leaf that was handed the same id.
* `internal/checkpoint/create.go` validates role and session strings through
  `ValidateCheckpointPayload`; it does not verify a lease.
* No host identity API exists anywhere in the repository. `AGENTS.md` threat
  model text (lines 38-46) excludes same-user in-repo symlink/reparse races and
  makes no promise against a hostile same-user process.
* Backlogit task-log `actor` is an external, informational field.

D10 therefore asked the repository to build a trust primitive its threat model
does not provide, and the first plan could not satisfy it.

## Decision (Option A, accepted by the operator)

Replace the agent-added host-authenticated controller-versus-leaf invoker
requirement with a **cooperative native-producer evidence contract**:

1. Operational evidence is accepted only when it is checked against (a) the
   existing lease role, session and phase read through `session.Status`,
   (b) the exact shipment, task and observed path state, and (c) a closed set
   of canonical producer validators.
2. Missing, duplicate or ambiguous state fails closed.
3. `enforce_session_per_shipment=false` fails closed for this classification.
4. Leaf containment is the explicit edit-only worker dispatch contract plus
   strict before/after path-state verification. It is not an authenticated
   invoker boundary.

### Honest residual limit (stated, not hidden)

The current CLI cannot authenticate who invoked it. It cannot distinguish a
deliberate hostile same-user process that carries copied credentials (session
id, workspace access) from the legitimate controller. The repository threat
model does not promise that defense. `session.Verify` is **not** claimed to
authenticate a caller; it only proves the supplied id equals the active lease.
Option A therefore guarantees: accidental or sloppy leaf writes, wrong-role,
wrong-phase, wrong-session, wrong-task, malformed, foreign-state and unknown
operational writes are detected and refused. It does not promise protection
against intentional forgery by a same-user adversary.

## Changed Contract Items

| Item | Prior contract | Option A contract |
|---|---|---|
| R3 | A delegated leaf cannot perform controller-only writes (authenticated). | Controller-only categories are accepted only through canonical producers bound to the lease; leaf containment is the edit-only dispatch contract plus strict state verification. |
| AC4 | Wrong role/phase **and leaf escalation** fail by invoker identity. | Wrong role/phase/session/operation fail by lease and producer evidence; invalid, unclaimed or unknown-class writes in controller categories fail. A well-formed write by the wrong actor, including a leaf inheriting the controller session environment, is not detected. Intentional same-user forgery is out of scope. |
| D10 | Host-authenticated actor context bound to the lease. | Cooperative evidence contract above; no invoker authentication is added or claimed. |

All other prior requirements (R1, R2, R4-R8, AC1-AC3, AC5-AC7) and decisions
(D1-D9) carry forward unchanged. The same-shipment placement (D6), the
immutable 252.001-T File Budget and v1 snapshot (D3, D5), the preserved Ship
lease and checkpoint (D8) and the historical recovery route (D9) are unchanged.

## Options Considered

| Option | Outcome |
|---|---|
| A. Cooperative native-producer evidence (chosen) | Buildable inside the existing trust model; honest residual limit. |
| B. Build a host identity / invoker authentication API | Large new trust surface outside the repository threat model; rejected as scope. |
| C. Drop controller-versus-leaf distinction entirely | Loses the edit-only leaf contract and exact-state verification; rejected. |

## Consequences

* A new superseding requirements record, product spec and plan are required
  (this record, the linked spec and plan). The prior FAIL is a predecessor
  record, not a failure of the new lineage.
* No new lease state, role-transfer API, public evidence-recording command or
  MCP tool, sandbox or retention work, `allowed_files` migration or second
  shipment is introduced.
* Ship's checkpoint `.backlogit/checkpoints/checkpoint-20261221-025718.json`,
  the Ship lease, the original snapshot and 252.001-T's File Budget are not
  touched.
