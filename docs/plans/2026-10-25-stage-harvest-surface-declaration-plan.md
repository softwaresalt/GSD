---
title: "Stage & Harvest Producer Declaration Contract and Queue-Wide Readiness Guard"
description: "Implementation plan for D919D5D3 and FE136189 (deliberation 043-DL): producer-side harness-surface:* declaration assignment in harvest and Stage templates/mirrors, post-assembly gsd harness resolve preflight, manifest checksum refresh, and Go contract test."
doc_type: plan
date: 2026-10-25
status: reviewed
deliberation: "docs/decisions/2026-10-25-stage-harvest-surface-declaration-deliberation.md"
deliberation_id: "043-DL"
stash_entries:
  - D919D5D3
  - FE136189
requires_plan_hardening: "no"
plan_review_verdict: "PASS"
plan_review_cycles: 2
plan_review_dispatch_mode: "multi-agent"
---

# Implementation Plan: Stage & Harvest Producer Declaration Contract (`043-DL`)

## Problem Frame

With `197-S` (Unit D) active in the Ship agent (`templates/agents/_ship.agent.md.tmpl` and
`.github/agents/_ship.agent.md`), Ship's pre-claim gate sequence (`T1 -> T2 -> T3 -> Claim`) runs
`gsd harness resolve --workspace . --shipment <id> --json` as its first mandatory pre-claim gate
(T1). The resolver (`internal/harnesssurfaces/surfaces.go`) enforces two Group 3 declaration rules:

1. Every task member (`-T`) in a shipment manifest must declare **exactly one** supported
   `harness-surface:<id>` label (`harness-surface:harness-architect` or `harness-surface:none`).
   A task without a `harness-surface:*` label fails closed with `StateUnresolved` (`exit_code: 2`)
   and reason code `DECLARATION_MISSING`.
2. Every feature member (`-F`) in a shipment manifest must declare **zero** `harness-surface:*`
   labels; any `harness-surface:*` label on a feature fails closed with `FEATURE_DECLARES_SURFACE`.

Prior to this work:

* `templates/skills/harvest/SKILL.md.tmpl` (lines 117–121, 229–234) and `.github/skills/harvest/SKILL.md`
  (lines 117–121, 229–234) only instructed the agent to declare `harness-surface:none` on
  **docs-route candidates** (P-002 docs-only route).
* `templates/agents/_stage.agent.md.tmpl` (line 581, Step 5.5 lines 627–670) and
  `.github/agents/_stage.agent.md` (lines 409–413, Step 5 lines 452–476) likewise mentioned
  `harness-surface:none` only for docs-route candidates and did not run a post-assembly
  `gsd harness resolve` check in Step 5 / Step 5.5.
* The 13 pre-existing queued shipments (`163-S`, `164-S`, `165-S`, `166-S`, `167-S`, `170-S`,
  `172-S`, `178-S`, `180-S`, `182-S`, `183-S`, `185-S`, `186-S`) lacked `harness-surface:*`
  labels on their 103 task members (`FE136189`). That queue-wide backlog data remediation and
  post-Go-port re-grounding has been executed in Stage during this session so all 13 existing
  queued shipments now resolve `HARNESS_READY` (`exit_code: 0`).

This plan implements the durable producer-side contract (`D919D5D3`) and regression test guard so
Stage and `harvest` never emit an undeclared task or an unverified shipment again.

## Requirements Trace

| Requirement | Source | Implementation Unit | Verification |
|---|---|---|---|
| **R1**: `harvest` assigns `harness-surface:harness-architect` or `harness-surface:none` to every created task (`-T`) by file budget and never assigns `harness-surface:*` to features (`-F`). | `D919D5D3`, `043-DL` | **U1** | `TestStageAndHarvestSurfaceDeclarationContract` |
| **R2**: Stage enforces per-task `harness-surface:*` assignment in Step 4, documents the Stage/operator migration/repair path for `DECLARATION_MISSING`, and runs a mandatory `gsd harness resolve` preflight in Step 5 / Step 5.5. | `D919D5D3`, `FE136189`, `043-DL` | **U2** | `TestStageAndHarvestSurfaceDeclarationContract` |
| **R3**: Installed dogfood mirrors (`.github/skills/harvest/SKILL.md`, `.github/agents/_stage.agent.md`) stay in sync with their templates and `.gsd/harness-manifest.yaml` SHA-256 checksums match raw LF bytes. | `P-008`, `AGENTS.md` Rule 5, `043-DL` | **U1**, **U2** | `TestStageAndHarvestSurfaceDeclarationContract` + `go test ./internal/verifyworkspace/...` |
| **R4**: Automated Go regression test verifies producer guidance and confirms all queued task-bearing shipments in `.backlogit/queue/` resolve `HARNESS_READY`. | `D919D5D3`, `FE136189`, `043-DL` | **U3** | `TestAllQueuedShipmentsResolveHarnessReady` |

## Implementation Units

### Unit U1: `harvest` Skill Producer Declaration Contract (Template + Dogfood Mirror)

* **Size / Complexity**: `S` / `low`
* **Declared Surface**: `harness-surface:none` (touches skill template and installed mirror only; no production Go code under `internal/` or `cmd/`)
* **Owned Files**:
  * `templates/skills/harvest/SKILL.md.tmpl`
  * `.github/skills/harvest/SKILL.md`
* **Execution Posture**: test-first (paired with U3 contract assertions; `.gsd/harness-manifest.yaml` checksum refresh is batched into U2 for single-task manifest file ownership)
* **Changes**:
  1. In **Phase 4, Step 3** and **Guardrails** of both `templates/skills/harvest/SKILL.md.tmpl`
     and `.github/skills/harvest/SKILL.md`, add the mandatory **Harness-surface declaration at task
     creation (P-004 / T1 resolver contract)** rule:
     * Every task (`-T`) MUST be assigned **exactly one** `harness-surface:*` label based on its
       file budget:
       * `harness-surface:harness-architect` when the task's file budget adds or modifies
         production code (e.g., Go packages under `internal/` or `cmd/`, `src/`, or
         target-workspace production source modules). **Mixed-budget precedence rule**: if any
         path in a task's file budget touches production code, the task MUST declare
         `harness-surface:harness-architect` even when paired with test, fixture, or documentation
         files.
       * `harness-surface:none` when the task's file budget touches ONLY templates (`templates/`),
         installed mirrors (`.github/`), documentation (`docs/`), registries/manifests (`.gsd/`),
         `.gitattributes`, CI workflows, spike findings, or test/fixture files (`*_test.go`,
         `tests/fixtures/`).
     * Feature items (`-F`) MUST NEVER carry any `harness-surface:*` label
       (`FEATURE_DECLARES_SURFACE` is a fail-closed error in `gsd harness resolve`).
     * Missing declarations are NEVER defaulted to `harness-surface:none` by the resolver; omitting
       the label causes Ship's T1 gate to halt with `UNRESOLVED / DECLARATION_MISSING`.
     * **Call-sequencing discipline (`backlogit` sizing seams)**: supply the `harness-surface:*`
       label on the step (1) `create_task` call's `labels` parameter (or in a dedicated
       `labels`-only `update_task` call during repair); never combine `labels` into `backlogit`'s
       mutually exclusive step (2) `size` or step (3) `complexity` `update_task` calls.
     * Preserve the existing **Docs-route candidates (P-002 docs-only route)** clause intact (docs-only
       tasks receive `harness-surface:none` and a prose note in the task body, and never receive
       `harness-ready` or `harness-verification-gated` from `harvest`).
  2. Introduce **zero** new `{{...}}` template variables so `templates/skills/harvest/SKILL.md.tmpl`
     (when rendered) and `.github/skills/harvest/SKILL.md` maintain byte-for-byte parity.
* **Acceptance Criteria**:
  * Both `templates/skills/harvest/SKILL.md.tmpl` and `.github/skills/harvest/SKILL.md` contain
    explicit rules for `harness-surface:harness-architect`, `harness-surface:none`,
    `FEATURE_DECLARES_SURFACE`, and `DECLARATION_MISSING`, plus the mixed-budget precedence and
    `labels` call-sequencing rules.
  * Rendering `templates/skills/harvest/SKILL.md.tmpl` with workspace variables matches
    `.github/skills/harvest/SKILL.md` byte-for-byte with zero unresolved `{{...}}` placeholders.
  * Markdown heading hierarchy passes MD001, MD025, and MD041 (P-008).

### Unit U2: Stage Agent Producer Contract, Step 5.5 Resolver Preflight & Manifest Checksum Refresh

* **Size / Complexity**: `M` / `low`
* **Declared Surface**: `harness-surface:none` (touches agent template, installed mirror, and `.gsd/harness-manifest.yaml` only; no production Go code under `internal/` or `cmd/`)
* **Depends On**: U1
* **Owned Files**:
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Execution Posture**: test-first (paired with U3 contract assertions)
* **Changes**:
  1. In `templates/agents/_stage.agent.md.tmpl` (Step 5.3 Create Tasks) and
     `.github/agents/_stage.agent.md` (Step 4 Harvest), add the **Harness-surface declaration
     mandatory at task creation (P-004 / T1 resolver contract)** bullet alongside the existing
     docs-route candidate and size/complexity rules, using the same workspace-portable language as U1:
     * Every task (`-T`) MUST receive **exactly one** `harness-surface:*` label
       (`harness-surface:harness-architect` if any path in its file budget adds or modifies
       production code under `internal/`, `cmd/`, `src/`, or target-workspace production source
       modules — mixed-budget tasks touching both production code and tests/docs MUST declare
       `harness-surface:harness-architect`; `harness-surface:none` if its file budget touches only
       templates, installed mirrors, docs, registries, workflows, spike artifacts, or test/fixture
       files).
     * Feature (`-F`) items MUST NOT carry any `harness-surface:*` label (`FEATURE_DECLARES_SURFACE`).
     * Supply `harness-surface:*` via `labels` at `create_task` time (or in a separate `labels`-only
       `update_task` call), never combined with the mutually exclusive `size` or `complexity`
       `update_task` seams.
     * **Migration / repair path for existing tasks (`DECLARATION_MISSING`)**: when an existing
       queued shipment returns `UNRESOLVED` on any Group 3 declaration reason code
       (`FEATURE_DECLARES_SURFACE`, `DECLARATION_MISSING`, `DECLARATION_MALFORMED`,
       `DECLARATION_DUPLICATE`, `DECLARATION_MIXED`, `SURFACE_UNSUPPORTED`), Stage or the operator
       repairs the task/feature labels via `backlogit_update_item` /
       `backlogit update <id> --labels "<comma-separated-labels>"` (preserving existing labels)
       after inspecting each task's file budget — never by defaulting missing declarations to `none`.
  2. In `templates/agents/_stage.agent.md.tmpl` (Step 5.5 Shipment Assembly, preserving
     `{{OP_GET_SHIPMENT_MCP}}`) and `.github/agents/_stage.agent.md` (Step 5 Shipment Assembly,
     using `backlogit_get_shipment`), add a mandatory post-assembly resolver preflight step with
     explicit three-way state handling:
     * After reading back the shipment manifest, run the read-only resolver preflight
       `gsd harness resolve --workspace . --shipment <shipment_id> --json`:
       1. `state == "HARNESS_READY"` (`exit_code == 0`): proceed to Ship handoff.
       2. `state == "UNRESOLVED"` (`exit_code == 2`) on any Group 3 declaration reason code
          (`FEATURE_DECLARES_SURFACE`, `DECLARATION_MISSING`, `DECLARATION_MALFORMED`,
          `DECLARATION_DUPLICATE`, `DECLARATION_MIXED`, `SURFACE_UNSUPPORTED`) or Group 2 manifest
          code (`NO_TASK_MEMBERS`): Stage MUST repair the offending member labels/manifest and
          re-run `gsd harness resolve` before completing Step 5 / Step 5.5.
       3. `state == "NO_HARNESS"` (`exit_code == 1`, Group 7: `MANIFEST_ENTRY_NOT_FOUND`,
          `INSTALLED_NOT_FOUND`, `CHECKSUM_MISMATCH`, `RENDER_MISMATCH`) or Group 5–6
          manifest/template errors: preserve the assembled shipment (since member declarations
          passed Group 3) and report the workspace harness installation/tuning blocker to the
          operator before Ship claims the shipment.
  3. Refresh the SHA-256 checksums (computed over raw LF bytes) in `.gsd/harness-manifest.yaml`
     for `.github/skills/harvest/SKILL.md` (modified in U1) and `.github/agents/_stage.agent.md`
     (modified in U2). For `.github/agents/_stage.agent.md`, mirror only the changed regions in
     Step 4 and Step 5 (preserving its dogfood custom sections and width-isolation manifest note).
* **Acceptance Criteria**:
  * Both `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` specify
    universal task `harness-surface:*` assignment, mixed-budget precedence, the
    `FEATURE_DECLARES_SURFACE` prohibition on features, the Group 3 (`DECLARATION_MISSING` et al.)
    repair path, and the Step 5 / Step 5.5 `gsd harness resolve` three-way preflight check.
  * `templates/agents/_stage.agent.md.tmpl` preserves `{{OP_GET_SHIPMENT_MCP}}` in Step 5.5.
  * `.gsd/harness-manifest.yaml` checksums for `.github/skills/harvest/SKILL.md` and
    `.github/agents/_stage.agent.md` equal the SHA-256 of their raw LF bytes.

### Unit U3: Go Contract & Queue-Readiness Regression Test in `internal/verifyworkspace/`

* **Size / Complexity**: `S` / `low`
* **Declared Surface**: `harness-surface:none` (touches `internal/verifyworkspace/stage_harvest_surface_contract_test.go` test file only; no production `.go` file modified)
* **Depends On**: U1, U2
* **Owned Files**:
  * `internal/verifyworkspace/stage_harvest_surface_contract_test.go`
* **Execution Posture**: test-first (confirm `TestStageAndHarvestSurfaceDeclarationContract` fails against pre-U1/U2 text or negative fixture before observing GREEN against U1/U2)
* **Changes**:
  1. Create `internal/verifyworkspace/stage_harvest_surface_contract_test.go` with two tests:
     * `TestStageAndHarvestSurfaceDeclarationContract(t *testing.T)`:
       * Reads `templates/skills/harvest/SKILL.md.tmpl`, `.github/skills/harvest/SKILL.md`,
         `templates/agents/_stage.agent.md.tmpl`, and `.github/agents/_stage.agent.md`.
       * Asserts each of the four files contains the required producer contract tokens and clauses:
         `harness-surface:harness-architect`, `harness-surface:none`, `FEATURE_DECLARES_SURFACE`,
         `DECLARATION_MISSING`, and the no-defaulting / mixed-budget precedence rules.
       * Renders `templates/skills/harvest/SKILL.md.tmpl` with the manifest's `variables_used` map
         and asserts byte-for-byte parity with `.github/skills/harvest/SKILL.md` and zero
         unresolved `{{...}}` placeholders.
       * Asserts both Stage files (`templates/agents/_stage.agent.md.tmpl` and
         `.github/agents/_stage.agent.md`) require the post-assembly `gsd harness resolve`
         preflight check and handle `HARNESS_READY`, `UNRESOLVED`, and `NO_HARNESS`.
       * Verifies that `.gsd/harness-manifest.yaml` carries matching SHA-256 checksums for
         `.github/skills/harvest/SKILL.md` and `.github/agents/_stage.agent.md`.
     * `TestAllQueuedShipmentsResolveHarnessReady(t *testing.T)`:
       * Enumerates all live shipment records (`*-S.md`) in `.backlogit/queue/`, extracts each
         shipment ID (`strings.TrimSuffix(name, ".md")`), and calls
         `res, err := harnesssurfaces.ResolveShipment(repo, shipmentID, nil)` directly (delegating
         manifest and `NO_TASK_MEMBERS` validation to `internal/harnesssurfaces`), asserting
         `err == nil`, `res.State == harnesssurfaces.StateHarnessReady`, and `res.ExitCode == 0`.
* **Acceptance Criteria**:
  * `go test ./internal/verifyworkspace/... -run "TestStageAndHarvestSurfaceDeclarationContract|TestAllQueuedShipmentsResolveHarnessReady"` passes.
  * `go test ./...` passes with zero regressions.

## Dependency Graph

```text
U1 (harvest template + mirror)
  └──> U2 (Stage template + mirror + manifest checksums)
         └──> U3 (verifyworkspace Go contract & queue-readiness tests)
```

The graph is linear and acyclic (`U1 -> U2 -> U3`).

## Decisions and Rationale

1. **Producer-side enforcement rather than resolver fallback (`043-DL` Option B)**:
   Defaulting missing `harness-surface:*` labels to `none` in `internal/harnesssurfaces/surfaces.go`
   would silently bypass P-004 RED verification whenever Stage or an operator forgets a label on a
   code task. Enforcing declaration at task creation (`harvest` + Stage Step 4) and verifying at
   shipment assembly (Stage Step 5 / Step 5.5) keeps the resolver fail-closed while preventing
   `DECLARATION_MISSING` at the source.
2. **Targeted region mirroring on `.github/agents/_stage.agent.md`**:
   `.github/agents/_stage.agent.md` is a customized dogfood agent definition (with explicit
   dogfood role-boundary and escalation clauses), whereas `.github/skills/harvest/SKILL.md`
   tracks `templates/skills/harvest/SKILL.md.tmpl`. Mirroring the exact prose blocks into both
   files and refreshing `.gsd/harness-manifest.yaml` checksums over raw LF bytes preserves existing
   dogfood customizations while keeping the producer contract identical across template and mirror.
3. **All three tasks declare `harness-surface:none`**:
   None of U1, U2, or U3 modifies production Go code under `internal/` or `cmd/` (U3 adds a
   `*_test.go` file only). Per P-004 and `FE136189`, all three tasks legitimately declare
   `harness-surface:none`.

## Risks and Caveats

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| CRLF vs LF line endings when computing `.gsd/harness-manifest.yaml` SHA-256 checksums on Windows | Medium | High | Write files with LF line endings and verify SHA-256 over raw LF bytes in `TestStageAndHarvestSurfaceDeclarationContract` and `verify-workspace`. |
| Future queued shipment added without `harness-surface:*` labels | Low | Medium | `TestAllQueuedShipmentsResolveHarnessReady` runs in `go test ./internal/verifyworkspace/...` and fails immediately if any queued task-bearing shipment in `.backlogit/queue/` is not `HARNESS_READY`. |
| Unintended template variable introduced in `harvest/SKILL.md.tmpl` | Low | Medium | Introduce zero new `{{...}}` variables; existing `TestAllTemplateFrontmatterConformity` and U3 assertions guard against unresolved placeholders. |

## Plan Hardening Signals

* **Public API, schema, or contract change**: **Absent** — no JSON schema (`schemas/`), CLI flag,
  or resolver reason code changes; strengthens producer instructions to satisfy the existing
  `harnesssurfaces` contract.
* **Security, auth, permission, or compliance-sensitive behavior**: **Absent** — no auth,
  credential, or containment boundary is modified.
* **Migration, backfill, destructive data/config action, or irreversible step**: **Absent** — the
  additive label assignment on the 13 queued shipments was completed non-destructively in Stage;
  the planned units touch only templates, mirrors, manifest checksums, and a Go test file.
* **External integration, operator checkpoint, or external dependency**: **Absent** — purely local
  templates, mirrors, and Go tests.
* **High runtime, rollout, or rollback risk**: **Absent** — single-commit rollback (`git revert`)
  cleanly restores all four markdown files, the manifest checksums, and the test file.

Requires plan hardening: no

## Runtime Verification and Closure

* **Changed Runtime Surfaces**: None (`internal/` production packages and `cmd/gsd` are unchanged;
  only templates, installed `.github/` mirrors, `.gsd/harness-manifest.yaml`, and a
  `verifyworkspace` test file are touched).
* **Verification Commands**:
  * `go test ./internal/verifyworkspace/...`
  * `.\gsd.exe harness resolve --workspace . --shipment <shipment_id> --json`
* **Operational Closure**: Standard post-merge closure artifact under `docs/closure/` with
  P-020 context compaction assessment.

## Plan Review

dispatch_mode: multi-agent
TOOL_OK: reviewer-subagent-dispatch
Dispatched personas (5): Architecture Strategist, Scope Boundary Auditor, Constitution Reviewer,
Template Integrity Reviewer, Schema-CLI-Docs Coupling Reviewer.
Review artifact: `docs/reviews/2026-10-25-stage-harvest-surface-declaration-plan-review.md`

### Cycle 1 Findings & Dispositions

decision: FAIL (1 P1, 6 P2, 5 P3)

| ID | Sev | Persona | Finding | Disposition |
|---|---|---|---|---|
| F1 | P1 | Schema-CLI-Docs Coupling / Template Integrity | Unit U3 and deliberation `043-DL` referenced `harnesssurfaces.ResolveHarnessSurfaces(repo, shipmentID)`, whereas the exported symbol in `internal/harnesssurfaces/surfaces.go` is `harnesssurfaces.ResolveShipment(workspaceRoot, shipmentID string, limits *harnessread.ReadLimits) (ResolutionResult, error)`. | **FIXED**: Updated Unit U3 and `043-DL` to call `harnesssurfaces.ResolveShipment(repo, shipmentID, nil)` and assert `err == nil`, `res.State == harnesssurfaces.StateHarnessReady`, and `res.ExitCode == 0`. |
| F2 | P2 | Architecture Strategist / Schema-CLI-Docs Coupling | Unit U2 Step 5 / Step 5.5 preflight did not distinguish the resolver's three states (`HARNESS_READY` exit 0, `NO_HARNESS` exit 1, `UNRESOLVED` exit 2) or cover all six Group 3 declaration reason codes (`FEATURE_DECLARES_SURFACE`, `DECLARATION_MISSING`, `DECLARATION_MALFORMED`, `DECLARATION_DUPLICATE`, `DECLARATION_MIXED`, `SURFACE_UNSUPPORTED`). | **FIXED**: Specified explicit three-way state handling in U2 (Group 2/3 `UNRESOLVED` repaired by Stage; Group 7 `NO_HARNESS` / Group 5–6 manifest errors preserved and reported as workspace installation/tuning blockers). |
| F3 | P2 | Architecture Strategist / Template Integrity / Schema-CLI-Docs Coupling | Unit U2's file-budget wording in `templates/agents/_stage.agent.md.tmpl` hardcoded `internal/` or `cmd/` and `backlogit_get_shipment` instead of matching Unit U1's workspace-portable phrasing, preserving `{{OP_GET_SHIPMENT_MCP}}`, and stating mixed-budget precedence. | **FIXED**: Aligned U1 and U2 on identical workspace-portable wording, added the mixed-budget precedence rule, and preserved `{{OP_GET_SHIPMENT_MCP}}` in `templates/agents/_stage.agent.md.tmpl`. |
| F4 | P2 | Architecture Strategist | Unit U3 pre-filtered `.backlogit/queue/*-S.md` by parsing frontmatter in `verifyworkspace` instead of delegating manifest and `NO_TASK_MEMBERS` validation directly to `harnesssurfaces.ResolveShipment`. | **FIXED**: Updated U3 so `TestAllQueuedShipmentsResolveHarnessReady` invokes `harnesssurfaces.ResolveShipment(repo, shipmentID, nil)` directly on every live `*-S.md` in `.backlogit/queue/`. |
| F5 | P2 | Template Integrity Reviewer | Unit U3 checked only four substring tokens without verifying render parity between `templates/skills/harvest/SKILL.md.tmpl` and `.github/skills/harvest/SKILL.md`. | **FIXED**: Extended `TestStageAndHarvestSurfaceDeclarationContract` in U3 to render `templates/skills/harvest/SKILL.md.tmpl` with `variables_used` and assert byte-for-byte parity with `.github/skills/harvest/SKILL.md`. |
| F6 | P3 | Schema-CLI-Docs Coupling | Note that `harness-surface:*` is passed on `create_task`'s `labels` parameter (or a separate `labels`-only `update_task` call) and never combined into `backlogit`'s mutually exclusive `size` or `complexity` `update_task` seams. | **FIXED**: Added explicit call-sequencing discipline to U1 and U2. |
| F7 | P3 | Architecture / Scope / Constitution | Note single-task ownership of `.gsd/harness-manifest.yaml` in U2 and confirm `TestStageAndHarvestSurfaceDeclarationContract` fails against pre-U1/U2 text before observing green. | **FIXED**: Recorded in U1 and U3 execution postures. |

### Cycle 2 Verdict (Post-Remediation)

All P1, P2, and P3 findings from the 5 dispatched persona subagents have been incorporated into
`docs/plans/2026-10-25-stage-harvest-surface-declaration-plan.md` and
`docs/decisions/2026-10-25-stage-harvest-surface-declaration-deliberation.md`. Zero P0 or P1
findings remain.

dispatch_mode: multi-agent
decision: PASS

