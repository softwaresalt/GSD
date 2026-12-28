---
title: "Go idiomatic design guidance"
doc_type: deliberation
date: 2026-12-28
source_stash_id: 3DF4EB99
status: decided
depth: lightweight
promote_to: plan
---

# Go Idiomatic Design Guidance

## Problem Frame

Stash `3DF4EB99`, a medium-priority feature selected explicitly by the operator,
asks for composition-oriented Go design guidance in
`templates/instructions/technology-go.instructions.md.tmpl` and its generated
`.github/instructions/go.instructions.md` mirror. Current guidance covers coding
conventions but not the requested design boundaries.

The operator authorized this one entry through Stage to one queued combined-mode
shipment. No other stash, queued feature, runtime behavior, language template,
or configuration change belongs to this scope. This is not a deferred expansion.

## Evidence and Constraints

- The manifest identifies the Go instruction as generated, not custom.
- `.github/instructions/coding-discipline.instructions.md` prohibits speculative
  abstractions for single-use code. New design guidance must reinforce simplicity.
- The current template has no customization variables and measures 1,231 tokens
  with the local GSD tokenizer. Literal searches found no guidance-specific test
  or existing token ceiling; a bounded growth check is appropriate.
- Existing renderer/conformance tests live under `internal/verifyworkspace/`.
- Root `render-self --check` already reports unrelated routing-induced drift in
  twelve installed agent/instruction artifacts, plus manifest and ignored bundle.
  Do not turn this feature into routing synchronization.
- Engram is degraded after the initial readiness failure and one retry. KBDB is
  disabled. Exact-path reads and literal searches provide the local evidence.

## Options

| Option | Fit | Risk | Effort |
|---|---|---|---|
| Concise conditional principles in the Go template | Covers every requested concept and preserves simplicity | Low, with tests for caveats and generated parity | Small |
| Long examples and mandatory architecture scaffolding | Excessive for an instruction overlay | Encourages speculative abstractions and token growth | Medium |
| Separate design document only | Keeps the instruction short | Misses the requested agent-facing template guidance | Small |

## Decision

Choose concise conditional principles in the Go template: approximately two new
level-two sections, no variables, dependencies, runtime code, or mandated package
layout. Treat SOLID as responsibility/cohesion and real substitution boundaries,
not Java-style inheritance or an interface-per-struct prescription.

Explain consumer-side small interfaces, accept interfaces/return concrete
structs as a contextual guideline, explicit composition and embedding limits,
dependency inversion/segregation, inward package dependency direction and ports/
adapters where justified, explicit constructor DI, and optional functional
options only for actual optional configuration.

Use one bounded template-conformance implementation task. Test before editing
the template, regenerate the mirror, update its manifest checksum, and refresh
the ignored bundle without publishing unrelated routing drift.

## Assumptions and Authority

The operator's autopilot authorization covers ordinary editorial choices and
retirement of this selected entry after assembly. It does not authorize merging.
A front-door interview and spike are unnecessary: intent is explicit, choices
are ordinary editorial trade-offs, and the implementation is grounded.

The Orchestrator explicitly approved checkpoint resumption and the installed
Stage Step 5.2a fallback: use `gsd shipment bind-branch` after creating the shipment.
No Backlogit custom-field edit or tooling update is required.

## Success Criteria

All requested concepts are present, conditional and idiomatic; existing sections
remain intact; the generated mirror and manifest agree; tests demonstrate RED
then GREEN; total Go instruction token count stays within a declared bounded
ceiling; only the task's File Budget is changed.

## Promotion

Source for `impl-plan`:
`docs/plans/2026-12-28-go-idiomatic-design-guidance-plan.md`.
