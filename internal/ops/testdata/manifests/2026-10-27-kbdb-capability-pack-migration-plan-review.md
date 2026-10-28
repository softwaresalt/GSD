---
title: "Plan Review: Migrate graphtor-docs Capability Pack to kbdb and Harden MCP Read-Only & Workspace Conversion"
description: "Multi-persona plan review record for docs/plans/2026-10-27-kbdb-capability-pack-migration-plan.md (deliberation 045-DL, stash entries FCD7A8CB, 77052F07, AFB84344, C8C7198D, 9D61A77E)"
doc_type: review
date: 2026-10-27
plan: "docs/plans/2026-10-27-kbdb-capability-pack-migration-plan.md"
deliberation_id: "045-DL"
dispatch_mode: "multi-agent"
decision: "PASS"
cycles: 2
---

# Plan Review: Migrate `graphtor-docs` Capability Pack to `kbdb` and Harden MCP Read-Only & Workspace Conversion (`045-DL`)

dispatch_mode: multi-agent
TOOL_OK: reviewer-subagent-dispatch

## Persona Coverage

| Persona | Identity File | Dispatch Mode | Cycle 1 Findings | Cycle 2 Status |
|---|---|---|---|---|
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Subagent (`arch-review`) | 1 P2 (`F1`), 1 P3 (`F2`) | PASS (remediated) |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Subagent (`scope-review`) | 0 findings | PASS |
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Subagent (`constitution-review`) | 1 P3 (`F3`) | PASS (remediated) |
| **Template Integrity Reviewer** | `.github/agents/subagents/template-integrity-reviewer.agent.md` | Subagent (`template-review`) | 0 findings | PASS |
| **Schema-CLI-Docs Coupling Reviewer** | `.github/agents/subagents/schema-cli-docs-coupling-reviewer.agent.md` | Subagent (`coupling-review`) | 0 findings | PASS |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Subagent (`security-review`, empty response) -> Inline rubric pass | 1 P2 (`F4`) | PASS (remediated) |

## Findings & Remediation Summary

1. **F1 (P2 — Architecture Strategist)**: `resolveSourceTemplate` in `internal/verifyworkspace/verify.go` now maps legacy `instructions/graphtor-docs.instructions.md.tmpl` / `templates/instructions/graphtor-docs.instructions.md.tmpl` to `templates/instructions/kbdb.instructions.md.tmpl` when the legacy template file is absent on disk (after U2's `git mv`), preventing a `missing-template-source` blocker on un-migrated external target manifests while keeping U1's `88`-rendered-artifact count intact.
2. **F2 (P3 — Architecture Strategist)**: `start.ps1(.tmpl)` and `start.sh(.tmpl)` in U2 accept both `"kbdb"` and legacy `"graphtor-docs"` in their sidecar enablement check.
3. **F3 (P3 — Constitution Reviewer)**: `.github/instructions/constitution.instructions.md` bumps `**Version**: 1.1.0` -> `**Version**: 1.1.1` in U2 Step 2 alongside the `graphtor-docs` -> `kbdb` capability overlay rename.
4. **F4 (P2 — Security Lens Reviewer)**: `scripts/convert-to-kbdb.ps1` in U3 checks `Test-IsReparsePoint` on `$WorkspacePath` and explicit `-BinaryPath` and runs `Assert-WorkspaceContainedPath` before reading (as well as writing) every MCP config candidate and `.kbdb\config\*.yaml` file.

## Gate Verdict

dispatch_mode: multi-agent
decision: PASS
