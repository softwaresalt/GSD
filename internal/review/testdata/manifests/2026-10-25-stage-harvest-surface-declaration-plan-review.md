---
title: "Plan Review: Stage & Harvest Producer Declaration Contract (043-DL)"
description: "Multi-persona adversarial plan review for docs/plans/2026-10-25-stage-harvest-surface-declaration-plan.md across 5 reviewer personas (Architecture Strategist, Scope Boundary Auditor, Constitution Reviewer, Template Integrity Reviewer, Schema-CLI-Docs Coupling Reviewer)"
doc_type: review
date: 2026-10-25
plan: "docs/plans/2026-10-25-stage-harvest-surface-declaration-plan.md"
deliberation: "docs/decisions/2026-10-25-stage-harvest-surface-declaration-deliberation.md"
deliberation_id: "043-DL"
stash_entries:
  - D919D5D3
  - FE136189
dispatch_mode: "multi-agent"
decision: "PASS"
cycles: 2
---

# Multi-Persona Plan Review: Stage & Harvest Producer Declaration Contract (`043-DL`)

* **Plan Path**: `docs/plans/2026-10-25-stage-harvest-surface-declaration-plan.md`
* **Deliberation**: `docs/decisions/2026-10-25-stage-harvest-surface-declaration-deliberation.md` (`043-DL`)
* **Dispatch Mode**: `multi-agent` (`TOOL_OK: reviewer-subagent-dispatch`)
* **Gate Decision**: `PASS` (after Cycle 1 remediation; 0 P0, 0 P1 remaining)

## Dispatched Persona Roster

| Persona | Subagent Type | Cycle 1 Verdict | Cycle 2 Verdict |
|---|---|---|---|
| **Architecture Strategist** | `Architecture Strategist` | `ADVISORY` (0 P0, 0 P1, 3 P2, 1 P3) | `PASS` |
| **Scope Boundary Auditor** | `Scope Boundary Auditor` | `PASS` (0 P0, 0 P1, 0 P2, 2 P3) | `PASS` |
| **Constitution Reviewer** | `Constitution Reviewer` | `PASS` (0 P0, 0 P1, 0 P2, 2 P3) | `PASS` |
| **Template Integrity Reviewer** | `Template Integrity Reviewer` | `PASS` (0 P0, 0 P1, 2 P2, 1 P3) | `PASS` |
| **Schema-CLI-Docs Coupling Reviewer** | `Schema-CLI-Docs Coupling Reviewer` | `FAIL` (0 P0, 1 P1, 2 P2, 1 P3) | `PASS` |

## Cycle 1 Consolidated Findings & Remediation Ledger

| ID | Severity | Raised By | Finding Summary | Remediation Applied in Cycle 2 |
|---|---|---|---|---|
| **F1** | **P1** | Schema-CLI-Docs Coupling Reviewer, Template Integrity Reviewer | Unit U3 (`TestAllQueuedShipmentsResolveHarnessReady`) and deliberation `043-DL` called `harnesssurfaces.ResolveHarnessSurfaces(repo, shipmentID)`, which does not exist in `internal/harnesssurfaces/surfaces.go`. The exported entrypoint is `harnesssurfaces.ResolveShipment(workspaceRoot, shipmentID string, limits *harnessread.ReadLimits) (ResolutionResult, error)`. | Updated Unit U3 in `docs/plans/2026-10-25-stage-harvest-surface-declaration-plan.md` and `docs/decisions/2026-10-25-stage-harvest-surface-declaration-deliberation.md` to call `harnesssurfaces.ResolveShipment(repo, shipmentID, nil)` and assert `err == nil`, `res.State == harnesssurfaces.StateHarnessReady`, and `res.ExitCode == 0`. |
| **F2** | **P2** | Architecture Strategist, Schema-CLI-Docs Coupling Reviewer | Unit U2 Step 5 / Step 5.5 preflight did not distinguish the resolver's three states (`HARNESS_READY` exit 0, `NO_HARNESS` exit 1, `UNRESOLVED` exit 2) or enumerate all six Group 3 declaration reason codes (`FEATURE_DECLARES_SURFACE`, `DECLARATION_MISSING`, `DECLARATION_MALFORMED`, `DECLARATION_DUPLICATE`, `DECLARATION_MIXED`, `SURFACE_UNSUPPORTED`). | Updated Unit U2 to define explicit three-way state handling: (1) `HARNESS_READY` (`exit_code: 0`) proceeds to Ship handoff; (2) `UNRESOLVED` (`exit_code: 2`) on any Group 3 declaration reason code or Group 2 `NO_TASK_MEMBERS` requires Stage to repair the offending member labels/manifest and re-run `gsd harness resolve`; (3) `NO_HARNESS` (`exit_code: 1`, Group 7) or Group 5–6 manifest errors preserves the assembled shipment and reports the workspace harness installation/tuning blocker to the operator. |
| **F3** | **P2** | Architecture Strategist, Template Integrity Reviewer, Schema-CLI-Docs Coupling Reviewer, Scope Boundary Auditor, Constitution Reviewer | Unit U2's file-budget wording in `templates/agents/_stage.agent.md.tmpl` hardcoded Go paths (`internal/` or `cmd/`) and literal `backlogit_get_shipment` in Step 5.5, and neither U1 nor U2 stated an explicit mixed-budget precedence rule. | Aligned U1 and U2 on identical workspace-portable classification language (`internal/`, `cmd/`, `src/`, or target-workspace production source modules), added the mixed-budget precedence invariant (any production code path in a task's budget requires `harness-surface:harness-architect`), and preserved `{{OP_GET_SHIPMENT_MCP}}` in `templates/agents/_stage.agent.md.tmpl` Step 5.5. |
| **F4** | **P2** | Architecture Strategist | Unit U3 proposed parsing shipment frontmatter in `verifyworkspace` and pre-filtering for `status: queued` and `-T` members instead of delegating manifest and `NO_TASK_MEMBERS` validation to `internal/harnesssurfaces`. | Simplified `TestAllQueuedShipmentsResolveHarnessReady` in U3 to enumerate all live shipment records (`*-S.md`) in `.backlogit/queue/` and invoke `harnesssurfaces.ResolveShipment(repo, shipmentID, nil)` directly. |
| **F5** | **P2** | Template Integrity Reviewer, Architecture Strategist | Unit U3 checked only four substring tokens without asserting render parity between `templates/skills/harvest/SKILL.md.tmpl` and `.github/skills/harvest/SKILL.md`. | Extended `TestStageAndHarvestSurfaceDeclarationContract` in U3 to render `templates/skills/harvest/SKILL.md.tmpl` with the manifest's `variables_used` map and assert byte-for-byte parity with `.github/skills/harvest/SKILL.md` and zero unresolved `{{...}}` placeholders. |
| **F6** | **P3** | Schema-CLI-Docs Coupling Reviewer | `backlogit`'s `update_task` enforces mutually exclusive mutation seams for `size` and `complexity` that cannot be combined with `labels`. | Added explicit call-sequencing guidance in U1 and U2 clarifying that `harness-surface:*` is supplied on `create_task`'s `labels` parameter (or a dedicated `labels`-only `update_task` call during repair). |
| **F7** | **P3** | Architecture Strategist, Scope Boundary Auditor, Constitution Reviewer | Clarify single-task ownership of `.gsd/harness-manifest.yaml` in U2 and red-before-green verification posture for U3. | Added explicit notes to U1 and U3 execution postures. |

## Final Gate Verdict

```text
dispatch_mode: multi-agent
decision: PASS
```
