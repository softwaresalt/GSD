---
attempts:
    - artifact: docs/reviews/workflow-operational-budgets-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 1
      p1_open: 7
      plan_revision: 2
      verdict: FAIL
latest_artifact: docs/reviews/workflow-operational-budgets-plan-review.md
latest_attempt: 1
p0_open: 1
p1_open: 7
plan_id: workflow-operational-budgets
plan_path: docs/plans/2026-12-21-workflow-operational-budgets-plan.md
plan_revision: 2
verdict: FAIL
---

## Latest Review Summary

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
