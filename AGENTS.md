---
title: gsd Agent Instructions
description: Authoritative rules for all agents operating in the gsd repository
doc_type: guide
source: AGENTS.md
---

# Agent Instructions

This file defines the authoritative rules for working in the gsd repository.

## Core Rules

1. **Workspace-local sandbox.** GSD and its supporting executables are owned by
   the current workspace and normally live in the repository-root `.bin/`
   directory. Templates may come from the workspace-local bundle or a trusted
   development checkout, but execution, generated artifacts, and mutable state
   must stay inside the workspace. Never require a shared user-home engine or
   traverse outside the workspace as normal operation. Historical `GSD_HOME`,
   `gsd home`, and global paths are legacy compatibility mechanisms only.

2. **Templates are the product.** This project produces template files, not application code. All templates must be technology-agnostic with `{{VARIABLE}}` placeholders for customization points.

3. **Environment agnostic.** All agents, skills, and generated artifacts must work across VS Code with GitHub Copilot, GitHub Copilot CLI, Codex, Cursor, Claude Code, and any environment supporting agent conventions. Do not use environment-specific APIs or assume a specific IDE.

4. **Discovery before generation.** Never generate harness artifacts without first running workspace discovery. The workspace profile drives all template composition.

5. **Verify after installation.** Every installation must end with a verification pass that confirms no unresolved template variables remain, all cross-references resolve, and multi-model adversarial review confirms template fidelity, overlay coherence, and cross-reference integrity.

6. **Preserve existing work.** When installing into a workspace that already has harness artifacts, back up originals before overwriting. Offer merge install as an alternative.

7. **Tuning is non-destructive.** The tuner proposes changes for review. Auto-apply is opt-in, not default. Backups are mandatory before any modification.

8. Memory date folders (`docs/memory/{YYYY-MM-DD}/`) use the UTC date, and all recorded dates and times are UTC (`Z`); see `.github/instructions/output-timestamps.instructions.md`.

## Quality Gates

```text
# All template files must have valid YAML frontmatter
# All Markdown must pass markdownlint heading hierarchy rules (MD001, MD025, MD041) — P-008
# No {{VARIABLE}} placeholders may remain in installed output
# All cross-references between installed artifacts must resolve
# All PR merges must use merge commits — squash and rebase are forbidden (P-009, Principle XI)
# When both stage and ship agents are installed (two-agent model), both must declare Role Boundary tables — P-010
# Agents must not work across parallel implementation branches or worktrees — P-016
# Dark factory mode must be explicit, bounded, local-review-first, telemetry-visible, and policy-preserving — P-017
# Required post-merge context compaction (mandatory compact-context invocation at Ship closure) is a mandatory closure gate — P-020
```

### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)

When Cycle 2 leaves unresolved C1-in-scope P0/P1 findings, emit `REMEDIATION_INTERVIEW_REQUIRED` and halt before Fix 3. Use the typed handoff `type: review_fix_remediation`, `threshold_kind: review_fix_cycles`, `threshold_count: 2`, `mode: remediation`, `handoff: inline`. The invoking controller is the Orchestrator when present; a standalone Ship session may perform the same strictly bounded inline handoff directly under the P-010 read-only carve-out.

Before the handoff, the controller compiles the P-013.6 payload and resolves `gsd routing resolve --workspace . --site ship --kind escalation --json`; the resolved `ship.escalation` route grounds `gsd-interview-me (mode: remediation)` and never supplies mutation authority. The skill is strictly read-only: it performs zero file, Git, backlog, checkpoint, receipt, or extension-grant writes. It cannot authorize `brainstorm`, `deliberate`, `plan`, or `spec` handoffs. `ESCALATION_DEGRADED` falls back to an operator halt rather than an ungrounded continuation.

The controller exclusively owns guarded Checkpoint V1 persistence, including dark-mode phase `review-cycle-2-remediation-interview`, and writes to the canonical `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json` only after an explicit bounded grant. Every finding must crystallize to exactly one P-021 C4 disposition: `FIX_IN_SCOPE`, `DEFER_C2`, `ACCEPT_RESIDUAL`, or `GRANT_EXTENSION`. An extension is `+1` by default and `+2` maximum; it enumerates only `FIX_IN_SCOPE` IDs and never expands `owned_paths` or the active File Budget.

Pure C1-failing out-of-scope residuals take the normal P-021 C2/C3/C5 capture path without a remediation interview. In P-017 dark mode, remediation never auto-assumes an answer or Cycle 3 authority: persist the pre-grounded `Q1..Q4` checkpoint, emit `DARK_MODE_HALTED`, clear `DARK_MODE_ACTIVE`, and wait for operator disposition. The preserved `Post-Fix Delta Check` remains non-consuming and does not advance or exhaust this cycle budget.

## Development Workflow

1. Identify the template to create or modify
2. Ensure the template works for at least 3 different technology profiles
3. Update the variable resolution table in install-harness SKILL.md
4. Test the template produces valid output when all variables are resolved
5. Keep one active implementation branch/worktree; only explicit Stage spike/research worktrees are exempt, and they cannot perform implementation, template/source/config mutation, shipment claim, PR preparation, or Ship execution (P-016)
6. Use dark factory mode only through the exact P-017 trigger (`Run pipeline in dark mode`) or its prompt shim (`/feature-flow-dark`); preserve P-001, P-009, P-014, P-016, P-020, local review readiness, CI/check handling, telemetry events, and post-merge closure

## Available Agents

| Agent | Purpose |
|---|---|
| `auto-mergeinstall` | Discover workspace and install a customized harness |
| `auto-tune` | Detect drift and propose harness updates |

## Available Skills

| Skill | Purpose |
|---|---|
| `workspace-discovery` | Scan target workspace and produce a profile |
| `install-harness` | Compose and install harness from templates |
| `tune-harness` | Detect drift and propose updates |
| `verify-harness` | Multi-model adversarial verification of installed artifacts |
| `doc-review` | Documentation quality review: cross-reference integrity, frontmatter, markdown structure, template variable drift; supports alternate model provider |
| `gsd-interview-me` | Socratic design-tree frontier interview and intent engineering (GROUND -> ELICIT -> CRYSTALLIZE) with runnable objective acceptance checks |

## Enabled Capability Packs

Capability packs are strictly external-tool integrations (`agent-engram`, `backlogit`, `kbdb`, `testdrive`). Core workflow protocols (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) are always active as part of the core harness and are not capability packs.

This dogfood harness has the following capability packs enabled. Packs with a dedicated overlay instruction are woven through the workflow per that instruction; instructionless packs such as `testdrive` are wired through their declared target artifacts. This is a pointer, not a manual.

| Pack | Overlay Reference |
|---|---|
| `backlogit` | `.gsd/backlog-registry.yaml` |
| `agent-engram` | `.github/instructions/agent-engram.instructions.md` |
| `kbdb` | `.github/instructions/kbdb.instructions.md` |
