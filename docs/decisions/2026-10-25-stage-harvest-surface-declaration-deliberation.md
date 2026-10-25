---
title: "Deliberation: Stage & Harvest Producer Declaration Contract and Queue-Wide harness-surface Readiness"
description: "Stage deliberation (P-021 C6) for deferred-scope-expansion stash entries D919D5D3 and FE136189 — closing the Stage/harvest producer gap for harness-surface:* task labels and re-grounding pre-Go-port queued shipments"
doc_type: deliberation
date: 2026-10-25
status: decided
deliberation_id: "043-DL"
agent: stage
stash_entries:
  - D919D5D3
  - FE136189
requires_plan_hardening: "no"
---

# Deliberation: Stage & Harvest Producer Declaration Contract and Queue-Wide `harness-surface:*` Readiness

## Problem Frame

With `197-S` (Unit D) landed, Ship's pre-claim sequence (`T1 -> T2 -> T3 -> Claim`) invokes
`gsd harness resolve --workspace . --shipment <id> --json` as its first mandatory gate (T1)
before claiming any shipment. Under `internal/harnesssurfaces/surfaces.go` (Group 3 reason codes)
and policy `P-004`:

1. Every task member (`-T`) of a shipment manifest MUST carry **exactly one** `harness-surface:<id>`
   label from the supported set (`harness-surface:harness-architect` or `harness-surface:none`).
   A task with zero `harness-surface:*` labels resolves `UNRESOLVED` (`exit_code: 2`) with
   `DECLARATION_MISSING`.
2. Every feature member (`-F`) of a shipment manifest MUST carry **zero** `harness-surface:*`
   labels; a feature carrying any `harness-surface:*` label fails closed with
   `FEATURE_DECLARES_SURFACE`.

Why `DECLARATION_MISSING` occurred across the queue and remains a risk for newly harvested tasks:

* **Producer contract gap (`D919D5D3`)**: `templates/agents/_stage.agent.md.tmpl` (Step 4) and
  `templates/skills/harvest/SKILL.md.tmpl` (Step 5.3 and Guardrails) — along with their installed
  mirrors `.github/agents/_stage.agent.md` and `.github/skills/harvest/SKILL.md` — only prescribed
  `harness-surface:none` for **docs-route candidates** (P-002 docs-only route). They never
  instructed Stage or `harvest` to assign `harness-surface:harness-architect` or
  `harness-surface:none` to code tasks, template tasks, test/fixture tasks, registry tasks, or
  spike tasks, and Stage Step 5.5 (Shipment Assembly) did not run a post-assembly
  `gsd harness resolve` preflight check.
* **Queue-wide legacy gap (`FE136189`)**: The 13 remaining queued shipments (`163-S`, `164-S`,
  `165-S`, `166-S`, `167-S`, `170-S`, `172-S`, `178-S`, `180-S`, `182-S`, `183-S`, `185-S`,
  `186-S`) were harvested before universal `harness-surface:*` labelling was enforced, so their
  103 task members lacked `harness-surface:*` labels and resolved `UNRESOLVED / DECLARATION_MISSING`.
  Additionally, the pre-Go-port shipments (`163-S`–`166-S` and `170-S`–`172-S`) still carried
  legacy Python path references in their feature/task notes and needed `dag-root` on the unblocked
  chain heads (`163-S` and `170-S`).

## P-021 C5/C6 Traceability, Duplicate Scan, and Late-Identifier Reconciliation

### Source References Carried Forward (P-021 C2/C6)

* **`D919D5D3`**:
  * Originating task: `191.003-T`
  * Originating feature: `191-F`
  * Originating shipment: `197-S`
  * Originating PR: `#5` (post-Go-port repo PR sequence)
  * Originating review-thread ID: `PRRT_kwDOVWDC_s6wEtVA`
* **`FE136189`**:
  * Originating tasks/features/shipments: `171-S` / `163-F` and `213-S` / `206-F` (fixed in PR `#509`), plus pre-existing sibling shipments `163-S`, `164-S`, `165-S`, `166-S`, `167-S`, `170-S`, `172-S`, `178-S`, `180-S`, `182-S`, `183-S`, `185-S`, `186-S`
  * Originating PR: `#509` (`chore/stage-208s-213s-portfolio`, commit `4acc7497`, session `baee8684-a8d4-4bd6-ba06-01fd8ac556d4`)
  * Originating review-thread IDs: `PRRT_kwDORzpWpM6qrPng` (`171-S`) and `PRRT_kwDORzpWpM6qrPoB` (`213-S`)

### Unconditional Duplicate Scan (Obligation A)

* **CLEAN DUPLICATE SCAN**: Scanned all active stash entries in `.backlogit/stash.jsonl` for
  `DECLARATION_MISSING`, `harness-surface`, `PRRT_kwDOVWDC_s6wEtVA`, `PRRT_kwDORzpWpM6qrPng`,
  `FE136189`, and `D919D5D3`. `FE136189` (queue-wide backlog data remediation) and `D919D5D3`
  (Stage/harvest producer template contract) are complementary halves of the same domain and are
  deliberated together in `043-DL`. Adjacent entries `1D0033E0` (non-Go portability of P-004 RED
  vocabulary) and `01191E1B` (historical P-002 label gate question, superseded by `042-DL` / `221-S`)
  cover distinct contract surfaces. Zero duplicate entries found; no merge/archive of duplicates required.

### Late-Identifier Reconciliation (Obligation B)

* Both `D919D5D3` and `FE136189` carry fully populated source-reference fields (originating PR
  number, review-thread IDs, task/feature/shipment IDs) with no `N/A` fields. Reconciliation is
  an idempotent no-op. Note: part (2) of `FE136189` (the `harness-architect/SKILL.md` line-wrapping
  `RENDER_MISMATCH`) was already resolved prior to this session and is guarded by
  `internal/verifyworkspace/harness_architect_render_parity_test.go`.

## Prior Learnings Consulted (Step 1.8)

* `docs/decisions/2026-10-08-171s-regrounding-and-reconcile-hygiene-deliberation.md` (`confidence: high`):
  Precedent for re-grounding pre-existing queued shipments when upstream architectural contracts
  land ahead of them.
* `docs/decisions/2026-10-19-docs-only-verification-gated-disposition-deliberation.md` (`042-DL`,
  `confidence: high`): Established the `harness-surface:none` vs `harness-verification-gated`
  separation — Stage declares `harness-surface:*` at harvest time based on file budget, while
  only `harness-architect` applies route labels (`harness-ready` or `harness-verification-gated`).

## Options Considered

| Option | Description | Pros | Cons |
|---|---|---|---|
| **Option A: Resolver Default to `none`** | Change `internal/harnesssurfaces/surfaces.go` so tasks without a `harness-surface:*` label default to `harness-surface:none`. | Zero backlog data edits needed. | Violates P-004 fail-closed design and `D919D5D3`'s explicit constraint ("without defaulting missing declarations to none"); silently exempts unlabelled code tasks from RED harness verification. |
| **Option B: Producer Declaration Contract + Queue Migration + Contract Test (Chosen)** | (1) Execute the queue-wide `harness-surface:*` assignment and Go-port re-grounding across all 13 queued shipments in Stage; (2) Update Stage and `harvest` templates + installed mirrors (+ `.gsd/harness-manifest.yaml` checksums) to require `harness-surface:*` on every task and a Step 5.5 `gsd harness resolve` preflight check; (3) Add a Go contract test in `internal/verifyworkspace/` asserting producer guidance and queue-wide `HARNESS_READY` resolution. | Preserves P-004 fail-closed semantics; prevents future `DECLARATION_MISSING` regressions at the producer boundary; verifies every queued shipment in `go test`. | Requires paired template/mirror edits and manifest checksum refresh. |
| **Option C: Ship-Side Auto-Repair at T1** | Allow Ship to infer and write `harness-surface:*` labels when T1 returns `DECLARATION_MISSING`. | Self-healing during Ship runs. | Violates P-010 role separation and contradicts `197-S` (Unit D), which explicitly specifies that `DECLARATION_MISSING` is repaired by the operator or Stage. |

## Chosen Direction & Rationale

Adopt **Option B**:

1. **Immediate Stage Backlog Remediation (`FE136189`, executed in this Stage pass)**:
   * Assigned `harness-surface:harness-architect` to all 19 task members across the 13 queued
     shipments whose file budgets add or modify production Go code under `internal/` or `cmd/`,
     and `harness-surface:none` to the remaining 84 task members whose budgets touch only
     templates, installed mirrors, documentation, registries, workflows, spike artifacts, or
     test/fixture files, preserving all existing task labels and keeping all feature (`-F`) items
     free of `harness-surface:*` labels.
   * Added `dag-root` to `163-S` and `170-S` (unblocked heads of the `163-S..166-S` and
     `170-S..172-S` chains) and appended `### Post-Go-Port Re-Grounding Note (2026-10-25)` to
     `155-F`, `156-F`, `157-F`, `157.001-T`, `158-F`, `162-F`, `162.010-T`, `162.011-T`,
     `164-F`, and `164.005-T`.
2. **Stage & Harvest Producer Declaration Contract (`D919D5D3`, planned & harvested for Ship)**:
   * Update `templates/skills/harvest/SKILL.md.tmpl` + `.github/skills/harvest/SKILL.md` and
     `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md` so that every
     harvested task (`-T`) is assigned **exactly one** `harness-surface:*` label
     (`harness-surface:harness-architect` when its file budget adds or modifies production code
     under `internal/` or `cmd/`; `harness-surface:none` when its file budget touches only
     templates, installed mirrors, docs, registries, workflows, or test/fixture files), while
     feature (`-F`) items NEVER receive a `harness-surface:*` label (`FEATURE_DECLARES_SURFACE`).
   * Add a mandatory post-assembly resolver preflight check in Stage Step 5 / Step 5.5 (`gsd harness resolve --workspace . --shipment <id> --json`) verifying the assembled shipment resolves `HARNESS_READY` (`exit_code: 0`) before handoff to Ship, plus an operator/Stage repair note for existing shipments that return `DECLARATION_MISSING`.
   * Refresh `.gsd/harness-manifest.yaml` SHA-256 checksums for `.github/skills/harvest/SKILL.md`
     and `.github/agents/_stage.agent.md`.
   * Add a Go contract test in `internal/verifyworkspace/` asserting: (a) template/mirror parity
     and required producer-declaration / preflight tokens in Stage and `harvest`, and (b) that
     every live shipment in `.backlogit/queue/` resolves `HARNESS_READY` under
     `harnesssurfaces.ResolveShipment(repo, shipmentID, nil)`.
