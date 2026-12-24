---
attempts:
    - artifact: docs/reviews/workflow-operational-budgets-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 1
      p1_open: 7
      plan_revision: 2
      verdict: FAIL
    - artifact: docs/reviews/workflow-operational-budgets-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 3
      plan_revision: 3
      verdict: FAIL
latest_artifact: docs/reviews/workflow-operational-budgets-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 3
plan_id: workflow-operational-budgets
plan_path: docs/plans/2026-12-21-workflow-operational-budgets-plan.md
plan_revision: 3
verdict: FAIL
---
# Plan review: workflow-operational-budgets

## Latest Review Summary

## Plan review — revision 3 targeted delta (Pass 2)

dispatch_mode: multi-agent
decision: FAIL

### Gate rationale
The sole targeted delta pass closes the original P0 and several P1s, but three concrete P1 blockers remain. MaxPlanReviewPasses is 2; do not revise/re-review or harvest from this plan. No P0 remains open.

### Closed prior findings
- Historical task-finish boundary: U5 verifies the original task commit against the immutable v1 snapshot and two-file File Budget, requires candidate ancestry, and accounts for every intervening first-parent commit exactly once through Stage disposition or repair receipts.
- One-way evidence chain and canonical selection: U2 rejects stale, missing, duplicate, conflicting, or unordered records and prevents receipts from authorizing their own publication.
- v1/v3/v4 observation semantics, legacy handling, Stage initial handoff, lifecycle coverage, lineage and Skill-C receipt consumers are specified in U1, U3, U6, and Lifecycle Applicability.

### P1 open
- **Trusted actor context is not executable in the current repository contract.** U2 requires host-authenticated controller-versus-delegated-leaf context but names no supported host interface or propagation bridge. Current internal/session/lease.go stores role/session identity, Verify accepts a caller-selected session ID, and the CLI exposes --session-id; checkpoint amendment also accepts --actor. The new invocation package alone cannot authenticate a same-workspace leaf or deliver identity to the current CLI producers. Identify a supported bridge and include its integration, or retain the fail-closed stop. (Security, Go, Architecture)
- **Role/phase/operation/producer matrix is still underspecified.** The current table groups multiple phases and names broad producer categories rather than every canonical operation, authority identity, allowed transition, and denied controller/leaf crossing. Stage readiness/disposition, Ship dispatch, implementation, task-finish, receipt reuse, pre-PR, and code/docs tasks need distinct rows with named producers and transitions. (Parity)
- **Pre-PR v2 receipt consumer is missing.** U7 upgrades the pre-PR receipt schema, but internal/workflow/close.go PrePRCloseAnchor still accepts only schema 1.0.0. Include and test the close-anchor v2 consumer; otherwise a v2 pre-PR receipt cannot satisfy closure. (Architecture)

### P2/P3 advisories
- Assign workflowPrePRReceipt schema changes in internal/workflow/receipts.go explicitly to U7 or U5.
- Add the exact existing-tool handoff command/read-back sequence and required Stage disposition fields.
- Explicitly map legacy head_sha to v2 task_head_sha and verified_candidate_head_sha.
- Use the executable formatting check gofmt -l . (or format then verify).

### Persona coverage
Targeted Pass 2 dispatched Architecture Strategist, Security Lens Reviewer, Agent-Native Parity Reviewer, Go Reviewer, and Scope Boundary Auditor. Scope review found no additional P0/P1. No source implementation, tests, builds, or linters were run by Stage.

## Plan review — revision 2

dispatch_mode: multi-agent
decision: FAIL

### Gate rationale
The full persona review completed, but the plan is not harvest-admissible. One P0 and seven P1 findings remain. The next step is one targeted revision and delta review only; do not harvest until a PASS is recorded.

### P0
- **Historical task-finish cannot satisfy the immutable task boundary.** Repair/Stage commits after the original task commit make the current all-delta check reject 252.001-T. Add a narrowly scoped historical verification path that proves the original commit against the original snapshot and File Budget, proves current HEAD descends from it, and accounts for every intervening commit through the same-shipment repair receipts and explicit Stage disposition. Do not widen the File Budget or rebaseline. (Architecture)

### P1
- **Evidence authority is underspecified.** Replace caller-asserted records with a role × phase × operation × producer matrix, define the trusted producer and authoritative identity sources, and bind exact transitions. Address controller-only operations without exposing a caller-written record API. (Architecture, Go, Security, Parity)
- **Evidence chain can self-authorize.** Define a one-way publication order, exact selection rules, and refusal for partial, stale, duplicate, or conflicting evidence; no record may authorize its own publication. (Architecture)
- **Version/observation semantics are incomplete.** Specify v1/v3/v4 observation sets, excluded versus unobserved runtime state, v1 compatibility, and lease/checkpoint lineage across Ship resume. (Architecture)
- **Receipt consumers are missing.** Include and version the current consumers in workflow lineage and Skill-C evidence validation; ensure they preserve the new authority evidence rather than dropping it. (Architecture)
- **Gate coverage is ambiguous.** State exactly when the contract is mandatory across Stage readiness/disposition, code and documentation tasks, and caller-supplied path handling. (Architecture)
- **Initial handoff is not executable.** Distinguish the existing guarded Stage handoff needed for this shipment from future behavior that depends on code Ship has not implemented yet. Do not require the new command before this shipment can hand off. (Architecture)
- **Authority resolution is ambiguous.** Define session/checkpoint selection and stale/conflicting record behavior; a delegated leaf sharing a Ship session must not gain controller write authority. (Parity, Security)

### P2/P3 advisories
- Name the safety mode; clarify evidence self-digest and package boundaries; add Go formatting, vet, lint and build checks to Ship verification; remove or justify a public CLI operation; define current-evidence selection and template/manifest mirror registration.

### Persona coverage
The prior multi-agent pass dispatched the required personas. Findings above are merged by contract issue; persona/model routing details beyond the available session handoff summary are not asserted here.

### Hardening and verification
Plan hardening is required and present, but must be revised to cover the historical recovery path, trusted evidence chain, authority boundaries, compatibility, and Ship-owned format/vet/lint/build checks. Stage must not run source tests, builds, or linters.
