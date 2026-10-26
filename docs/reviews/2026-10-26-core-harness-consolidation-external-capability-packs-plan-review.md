---
title: "Plan Review: Core Harness Consolidation and External-Tool-Only Capability Packs (044-DL)"
description: "Multi-persona adversarial plan review for docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md covering stash entries 8DEEF042 and 0F6B2B3B"
doc_type: review
date: 2026-10-26
plan: "docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md"
deliberation: "docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md"
deliberation_id: "044-DL"
dispatch_mode: "multi-agent"
decision: "PASS"
cycles: 2
---

# Plan Review: Core Harness Consolidation and External-Tool-Only Capability Packs (`044-DL`)

* **Plan Reviewed**: `docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md`
* **Deliberation Reviewed**: `docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md` (`044-DL`)
* **Stash Entries Covered**: `8DEEF042`, `0F6B2B3B`
* **Dispatch Mode**: `multi-agent` (`TOOL_OK: reviewer-subagent-dispatch`)
* **Dispatched Personas (5)**:
  1. `Architecture Strategist`
  2. `Scope Boundary Auditor`
  3. `Constitution Reviewer`
  4. `Template Integrity Reviewer`
  5. `Schema-CLI-Docs Coupling Reviewer`
* **Final Gate Decision**: `PASS` (after Cycle 1 remediation)

## Cycle 1 — Parallel Persona Findings & Dispositions

`decision: FAIL` (0 P0, 2 P1, 5 P2, 5 P3)

| ID | Severity | Persona(s) | Location | Finding Summary | Disposition |
|---|---|---|---|---|---|
| **F1** | **P1** | Template Integrity, Scope Boundary, Schema-CLI-Docs Coupling | Plan §Unit U2 (`212.002-T`) | Unit U2 installed `.github/skills/skill-search/SKILL.md` without copying and registering its two companion scripts `scripts/search.ps1` and `scripts/search.sh` (`templates/skills/skill-search/scripts/search.{ps1,sh}`), which `skill-search/SKILL.md` invokes, `install-harness` Step 2.4 requires copying, `tune-harness` Step 1.4 item 6 treats as P0 Breaking if absent, and `internal/verifyworkspace/verify.go` (`resolveSourceTemplate`) already resolves via `template: "skill-search pack script"`. | **FIXED**: Added `scripts/search.ps1` and `scripts/search.sh` to U2's Owned Files and `.gsd/harness-manifest.yaml` registration (`primitive: 6`, `template: "skill-search pack script"`), and updated the expected post-U2 `rendered` artifact count from `78` to `80` (`64 + 14 skills + 2 skill-search scripts`). |
| **F2** | **P1** | Template Integrity | Plan §Unit U1 & §Unit U2 (`doc-review`, `security-audit`) | (a) U1/U2 bound `ALT_DOC_REVIEW_PROVIDER` and `ALT_DOC_REVIEW_FAMILY` to `"none"` by default, but `templates/skills/doc-review/SKILL.md.tmpl` and `.github/skills/install-harness/SKILL.md` stated that Tier 2 fallback occurs only when those variables resolve to empty strings. (b) `{{SECURITY_CONFIG_RULES}}` and `{{SECURITY_OWASP_PATTERNS}}` are interpolated inside single backticks in Markdown table cells in `security-audit/SKILL.md.tmpl`, requiring single-line, backtick-free, pipe-free values. | **FIXED**: Updated U2 (`doc-review/SKILL.md.tmpl`) and U3 (`install-harness/SKILL.md`) so both empty strings and `"none"` trigger Tier 2 default fallback, and pinned exact single-line, backtick-free, pipe-free strings for `SECURITY_CONFIG_RULES` and `SECURITY_OWASP_PATTERNS` in U1 and U2. |
| **F3** | **P2** | Schema-CLI-Docs Coupling | Plan §Unit U1 Change 3 (`internal/schemacontracts/schemacontracts.go:404`) | `schemacontracts.RemovedPackSiteKey` only returned a deduplication key for `RemovedPackWarningKind` (`"removed-capability-pack"`), so `VerifyWorkspaceMap` (`internal/verifyworkspace/verify.go:1469,1481`) would not deduplicate `legacy-{manifest,config,profile}-capability-pack` warnings emitted by both `CollectContractStateWarnings` and `ClassifySchemaError`. | **FIXED**: Broadened `RemovedPackSiteKey` in U1 (`212.001-T` Change 3) to return `path\|field\|legacy_value` for both `RemovedPackWarningKind` and `legacy-{manifest,config,profile}-capability-pack` warnings. |
| **F4** | **P2** | Template Integrity | `templates/skills/brainstorm/SKILL.md.tmpl:219-223`, `internal/verifyworkspace/verify.go` | `brainstorm/SKILL.md.tmpl` interpolated `{{OP_CREATE_MCP}}` and `{{STATUS_QUEUED}}` inside a clause scoped to `When backlog-md is the installed backlog tool` (repeating the PR #409 round-3 mis-rendering defect), and `deriveTemplateVariables` lacked a fallback for `FORMAT_FIX_COMMAND`. | **FIXED**: Updated U2 to replace `{{OP_CREATE_MCP}}`/`{{STATUS_QUEUED}}` in `brainstorm/SKILL.md.tmpl`'s `backlog-md` clause with `backlog-md`'s literal `task_create` and `"To Do"` (preserving `.tmpl`/mirror byte parity), and added `FORMAT_FIX_COMMAND` fallback derivation in U1. |
| **F5** | **P2** | Scope Boundary, Template Integrity, Schema-CLI-Docs Coupling | Plan §Unit U3 (`212.003-T`) | Unit U3 updated `.github/skills/install-harness/SKILL.md` without its direct callers `.github/prompts/install-harness.prompt.md` and `.github/agents/auto-mergeinstall.agent.md`, both of which still advertise all 8 capability packs. | **FIXED**: Added `.github/prompts/install-harness.prompt.md` and `.github/agents/auto-mergeinstall.agent.md` (and their manifest checksum refreshes) to U3, and added an explicit `## Scope Boundaries` section to the plan. |
| **F6** | **P2** | Scope Boundary | Plan §Unit U1 Changes 2 & 5 | Clarify why `CheckAgentSkillReferences` retains `SkillRefKnownTemplate` for partial/starter target workspaces and add an unconditional check in `TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace` (in U2) that all 29 `CoreTemplateSkillNames` and all 19 core skills exist in `.github/skills/` in the dogfood repository. | **FIXED**: Documented in `044-DL`, U1 (`212.001-T`), and U2 (`212.002-T`), with exact final counts (`84`/`12`/`96`) and unconditional `TestAgentSkillReferencesDogfoodWorkspace` in U2. |
| **F7** | **P3** | Architecture Strategist, Scope Boundary, Constitution Reviewer | Plan §Scope Boundaries & §Units U1–U3 | Delegate `verifyworkspace.FoldedCorePacks` to `schemacontracts.FoldedCoreCapabilityPacks` and `deploy.isFoldedCorePack` to `verifyworkspace.IsFoldedCorePack`; document the multi-file batch sizing rationale and note that U2/U3 take the standard code route with `harness-ready` and an empty expected-RED roster per P-004 item 4. | **FIXED**: Recorded across `## Scope Boundaries and Multi-File Batch Sizing Rationale` and Units U1–U3. |
| **F8** | **P1** | Copilot PR #12 Review (`PRRT_kwDOVWDC_s6wHKae`) | Plan §Unit U2 & §Unit U3 (`docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md:191`) | Removing the 5 folded pack names leaves core protocols inactive because unowned consumers still require those packs (`templates/foundation/AGENTS.md.tmpl:143–176`, `templates/skills/runtime-verification/SKILL.md.tmpl:43–57`, `templates/skills/review/SKILL.md.tmpl:198–200`, `templates/skills/operational-closure/SKILL.md.tmpl:38–54`, `templates/skills/plan-harden/SKILL.md.tmpl:42–45`, `templates/skills/safety-modes/SKILL.md.tmpl`, and the 4 core instruction templates). | **FIXED**: Extended U2 (`212.002-T`) to update the headers of the 4 core instruction templates (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`), render/install `.github/instructions/{browser-verification,continuous-learning,strict-safety,release-observability}.instructions.md`, and register them in `.gsd/harness-manifest.yaml` (`84` rendered, `12` skipped, `96` total), and extended U3 (`212.003-T`) to migrate consumer activation conditions in `AGENTS.md.tmpl` (+ `AGENTS.md`), `copilot-instructions.md.tmpl`, `adversarial-review.instructions.md.tmpl`, `runtime-verification`, `review`, `operational-closure`, and `plan-harden` (+ mirrors and checksums) and verify a fresh `standard` installation with `capability_packs: []` (`TestStandardPresetNoCapabilityPacksCoreProtocolsActive`). |
| **F9** | **P2** | Copilot PR #12 Review (`PRRT_kwDOVWDC_s6wHKam`) | Plan §Unit U1 & §Unit U2 (`docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md:108`) | Keeping a relaxed `len(rend) >= 64` check and gating the all-core-skills assertion behind `len(rend) >= ...` in `verify_test.go` allows removing a newly installed core skill and its manifest entry without failing `TestVerifyWorkspaceOnRepository`. | **FIXED**: Restricted the relaxed count check to U1 (`212.001-T`) as a transitional step only, and gave U2 (`212.002-T`) ownership of `internal/verifyworkspace/verify_test.go` to require the exact final counts (`len(rend) == 84`, `len(skip) == 12`, `len(manifestArtifacts) == 96`) and unconditionally assert in `TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace` that all 15 template skills + 4 global skills (`19` core skills from `155.005-T`, and all `29` `CoreTemplateSkillNames`) exist in `.github/skills/` and resolve `INSTALLED` (zero `KNOWN_TEMPLATE` exemptions). |

## Cycle 2 — Post-Remediation Verification

All P1, P2, and P3 findings from Cycle 1 and PR #12 Copilot review have been verified as resolved in
`docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md`,
`docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md`,
and the harvested backlog items (`212-F`, `212.001-T`, `212.002-T`, `212.003-T`):

* **Architecture Strategist**: Single authoritative `schemacontracts.FoldedCoreCapabilityPacks` map delegated through `verifyworkspace` and `deploy`; linear acyclic dependency graph `212.001-T -> 212.002-T -> 212.003-T`.
* **Scope Boundary Auditor**: Width isolation and file budgets verified across all 3 tasks; `Scope Boundaries and Multi-File Batch Sizing Rationale` explicit.
* **Constitution Reviewer**: Principles I–XI and policies P-002, P-004, P-006, P-008, P-010, and P-021 C5/C6 satisfied.
* **Template Integrity Reviewer**: All 14 skill templates, 4 core instruction templates/mirrors, 9 H2->H1 title promotions, 2 `skill-search` companion scripts, `doc-review` `"none"` fallback, `brainstorm` `backlog-md` literal fix, `security-audit` table-safe strings, and consumer activation condition migrations (`AGENTS.md.tmpl`, `copilot-instructions.md.tmpl`, `runtime-verification`, `review`, `operational-closure`, `plan-harden`, `safety-modes`) verified.
* **Schema-CLI-Docs Coupling Reviewer**: `RemovedPackSiteKey` deduplication, 3-pack registry, frozen schema immutability, exact `84`/`12`/`96` manifest/rendered counts, unconditional `TestAgentSkillReferencesDogfoodWorkspace`, `TestStandardPresetNoCapabilityPacksCoreProtocolsActive`, and prompt/agent/skill synchronization verified.

```text
dispatch_mode: multi-agent
decision: PASS
```
