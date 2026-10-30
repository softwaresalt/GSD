---
title: "Closure-Condition Lifecycle & Core gsd Ship/Reconcile Template Alignment Plan"
description: "Deliver the closure-condition schema validator, corpus linter, and open-condition scanner in internal/gates/ (9DC3BFCF P6, FD5BE5EA P2); operational-closure skill + mirror + 170-S closure frontmatter alignment (FD5BE5EA P2, 9DC3BFCF P6, 072B7DF6 Item 6, 3B43CE5A); shipment-reconcile and workflow-policies LOCK_TOKEN migration, Post-Mode HALT ordering, INV-6/INV-11/P-009/D6 alignment (072B7DF6, 5C870EB2, 184EA051, AF0CC40E, 46A985E5, 9D8C4949, E5951CCC); Ship template and mirror re-alignment for P2 open-condition backlog items, P-014 vs cascade-close approval separation, P-018 dark-mode PASS, mode:post invocation, and stash follow-up/cleanup steps (FD5BE5EA, 072B7DF6, 5C870EB2, FD85BC61, 72676271); and Orchestrator Step 0 open-condition surfacing, Stage Step 5.5 predecessor open-condition check, and harness-manifest checksum refresh (E9595107 P4, 3E1939FD P5, F2D11D61)"
doc_type: plan
date: 2026-10-30
plan_id: "closure-condition-lifecycle-and-template-alignment"
artifact_version: 1
revision: 4
plan_revision: 4
plan_review_cycles: 4
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "220-F"
shipment_id: "227-S"
deliberation_path: "docs/decisions/2026-10-30-closure-condition-lifecycle-and-template-alignment-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-closure-condition-lifecycle-and-template-alignment-deliberation.md covering stash entries FD5BE5EA, E9595107, 3E1939FD, 9DC3BFCF, F2D11D61, 072B7DF6, 5C870EB2, FD85BC61, 72676271, 184EA051, AF0CC40E, 46A985E5, 9D8C4949, 3B43CE5A, and E5951CCC"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review-attempt-01.md"
  - "updated to revision 2 to remediate PR #54 Copilot review thread PRRT_kwDOVWDC_s6x1OIm (add narrowly scoped P2 open-closure-condition tracking carve-out to the Role Boundary Backlog row in templates/agents/_ship.agent.md.tmpl and .github/agents/_ship.agent.md and to P-010 in workflow-policies.md(.tmpl))"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/review-history/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review-attempt-02.md"
  - "updated to revision 3 to remediate PR #54 round-2 Copilot review threads PRRT_kwDOVWDC_s6x1c0V (require Stage Step 5.5 to wire blocks edges onto each unresolved open-condition backlog_item_id in addition to the predecessor shipment and add a post-ship successor assembly regression test in 220.001-T) and PRRT_kwDOVWDC_s6x1c0c (refresh .gsd/harness-manifest.yaml checksums in each task that modifies a mirror so TestManifestReportsNoDriftForActivatedSurfaces passes per-task)"
  - "review attempt 3: PASS (plan revision 3) -> docs/reviews/review-history/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review-attempt-03.md"
  - "updated to revision 4 to remediate PR #54 round-3 Copilot review threads PRRT_kwDOVWDC_s6x1mim (wire EvaluatePredecessorClosureComplete into runGatePipelineTopology pre_claim in internal/cli/cli.go with CLI regression tests in internal/cli/cli_test.go under Unit 1 / 220.001-T) and PRRT_kwDOVWDC_s6x1mi4 (move docs/closure/170-S-162-F-post-merge-closure.md RA-2 governance field normalization into Unit 1 / 220.001-T so LintClosureConditionsInDir live-corpus assertion passes in 220.001-T)"
  - "review attempt 4: PASS (plan revision 4) -\u003e docs/reviews/review-history/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review-attempt-04.md"
review_manifest: docs/reviews/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review.md
---

# Implementation Plan: Closure-Condition Lifecycle & Core `gsd` Ship/Reconcile Template Alignment (`227-S` / `220-F`)

## Problem Frame

Fifteen stash entries (`FD5BE5EA`, `E9595107`, `3E1939FD`, `9DC3BFCF`, `F2D11D61`, `072B7DF6`, `5C870EB2`, `FD85BC61`, `72676271`, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, and `E5951CCC`) were deliberated in `docs/decisions/2026-10-30-closure-condition-lifecycle-and-template-alignment-deliberation.md` (`CAP-1`, Batch 3 of 4):

1. **Closure-Condition Lifecycle (`FD5BE5EA` P2, `E9595107` P4, `3E1939FD` P5, `9DC3BFCF` P6, paired with `F2D11D61` / `docs/design-docs/2026-10-07-gsd-requirements-carryover.md`)**:
   - **P6 (`9DC3BFCF`)**: Enforce and lint that every closure condition in `docs/closure/*.md` carries `condition` (non-empty string), `satisfied` (strict boolean), and `evidence` (non-empty string), and whenever `satisfied: false` (an open condition awaiting post-closure attestation) also carries `owner`, `due_utc` (strict UTC ISO-8601 `Z`), `attestation_evidence`, and `escalation_path` (plus optional `backlog_item_id`), while preserving 100% backward compatibility for existing `satisfied: true` historical closure records in `docs/closure/`.
   - **P2 (`FD5BE5EA`, `PRRT_kwDOVWDC_s6x1OIm`)**: Model open (`satisfied: false`) closure conditions on `READY_WITH_CONDITIONS` closures as first-class backlog items with `owner`, `due_utc`, `attestation_evidence`, and `escalation_path`, plus `blocks` edges from dependent successor shipments, in `templates/agents/_ship.agent.md.tmpl`, `templates/skills/operational-closure/SKILL.md.tmpl`, and their `.github/` mirrors, and add a narrowly scoped **P2 open-closure-condition tracking carve-out** to the `## Role Boundary (NON-NEGOTIABLE)` `Backlog` row (both `Allowed` and `Forbidden` columns) in `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md` (and `## P-010: Agent Role Boundary` in `workflow-policies.md(.tmpl)`) so Ship's P-010 pre-mutation self-check permits creating `closure-condition` tasks and wiring successor `blocks` edges during post-merge closure without triggering a P-010 halt.
   - **P4 (`E9595107`)**: Surface open `READY_WITH_CONDITIONS` closures at session start in `templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` Step 0 with `owner`, computed UTC age, `due_utc`, and blocked successor shipments.
   - **P5 (`3E1939FD`, `PRRT_kwDOVWDC_s6x1c0V`)**: Add a predecessor open closure-condition check in `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` Step 5 / Step 5.5 before assembling a shipment so any open predecessor condition is surfaced (`PREDECESSOR_OPEN_CLOSURE_CONDITION`) and wired via an explicit `blocks` edge onto **each unresolved open-condition `backlog_item_id`** in addition to the predecessor shipment (never `dag-root`), ensuring a successor assembled *after* its predecessor has already shipped remains blocked by the non-terminal `backlog_item_id` task as well as `pipeline-topology` `pre_claim` (`PREDECESSOR_CLOSURE_INCOMPLETE`).

2. **Core `gsd` Ship, Orchestrator, Reconcile, Policy, and Closure Template/Mirror Alignment (`072B7DF6`, `5C870EB2`, `FD85BC61`, `72676271`, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, `E5951CCC`)**:
   - **Operator Directives (NON-NEGOTIABLE)**:
     1. The upstream workspace formerly referred to as `intercom-go` in `072B7DF6` and `5C870EB2` is now called **`intercom`** (noting `formerly intercom-go` only where citing historical file paths).
     2. `agent-intercom` was permanently removed in `216-S`. Do NOT re-introduce any `agent-intercom` capability pack, template, or reference.
   - **Approval & P-018 Wording Alignment (`072B7DF6` Item 2, `5C870EB2` Items 1–2)**:
     - Explicitly separate P-014 PR merge approval (including `"merge approved"` messages and `DARK_MODE_ACTIVE` `merge_approval_pre_authorized: true`) from per-closure destructive approval for mutating `gsd shipment cascade-close` in `_ship.agent.md(.tmpl)` and `_orchestrator.agent.md(.tmpl)`.
     - Clarify in `_ship.agent.md(.tmpl)` Steps 7b and 14 (and mirror Step 4) that the P-018 Copilot-Review Completion Gate applies in full in dark factory mode once Copilot is engaged, and include P-018 PASS (`SATISFIED` or `NOT_APPLICABLE`) in the Step 14 dark-mode approval checklist.
   - **Reconcile & Policy Contract Alignment (`072B7DF6` Items 1 & 4–5, `5C870EB2` Items 3–4, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `E5951CCC`)**:
     - Migrate `shipment-reconcile/SKILL.md(.tmpl)` `acquire_lock`/`release_lock` calls to capture `LOCK_TOKEN=<token>` into an in-memory variable at Pre-Mode step 1, pass `-Token <token>` / `--token <token>` on release in Post-Mode step 6 (and on any `HALT` release), and treat a non-zero release exit (ownership unverified) as an operator-surfaced refusal/HALT rather than a warning (`184EA051`).
     - Order `shipment-reconcile` Post-Mode `HALT — restore archives` as: **`restore` (under P-007 G1 approval + revalidation) -> `re-run mode: post` -> `commit only on PROCEED`** (`072B7DF6` Item 1.1, `5C870EB2` Item 3.2).
     - Align INV-6 engine-inertness wording (`072B7DF6` Item 1.2), state the `selected_close_path` <-> `pre_close.close_path_selection` mapping once (`072B7DF6` Item 1.3), define `D6` and `INV-12` anchors at first mention (`072B7DF6` Item 1.4), remove any duplicated step-3 prose (`072B7DF6` Item 1.5), verify no literal `{{id}}` placeholder leaks (`072B7DF6` Item 5), clarify that a torn/ambiguous out-of-manifest `parent_id` descendant ID of a qualifying root-feature candidate forces `SAFE_CLOSE` for that candidate (`9D8C4949`), reconcile any self-contradictory "out of scope" phrasing (`AF0CC40E`), add an inline P-009 merge-commit reminder (`46A985E5`), and align P-015 INV-11 in `workflow-policies.md(.tmpl)` with `shipment-reconcile` so `RECONCILE_FAIL_NO_SAFE_RECORD_TRANSITION` keys on Step 0(c)'s **selected** close path not being `CASCADE` (`E5951CCC`).
   - **Operational-Closure Alignment (`072B7DF6` Item 6, `3B43CE5A`)**:
     - Fix `operational-closure/SKILL.md(.tmpl)` Output to compare the closure artifact's canonical `merge_commit_sha` (and legacy `merge_commit` if present) to the evidence record's `merge_commit_sha` (`072B7DF6` Item 6), and teach Step 2 to carry the `shipment-reconcile` `linked_deliberation_disposition` record and its durable advisories (`ENGINE_SEMANTICS_UNVERIFIED`, `ENGINE_LINE_UNVERIFIED_ADVISORY`, `stranded_linked_deliberation`, `planning_error`) into the closure checklist/summary (`3B43CE5A`).
   - **Ship Mirror Alignment (`FD85BC61`, `72676271`)**:
     - Re-align `.github/agents/_ship.agent.md` with `templates/agents/_ship.agent.md.tmpl` so Closure Tasks invoke `shipment-reconcile` in `mode: pre`, `mode: safe-close`, P-007 archive-integrity verification, and `mode: post` (`72676271`), restore dropped PR-lifecycle and post-merge `Stash follow-up items` and `Source artifact cleanup` steps (with zero `agent-intercom` references!), restore `7c.` sub-numbering, and resolve `<owner/name>` to `softwaresalt/GSD` and `{{DEFAULT_BRANCH}}` to `main` (`FD85BC61`).

## Requirements & Traceability Matrix

| Requirement ID | Source Stash / Thread | Description | Target Unit |
|---|---|---|---|
| **R1** | `9DC3BFCF` (P6), `FD5BE5EA` (P2), `E9595107` (P4), `3E1939FD` (P5), `PRRT_kwDOVWDC_s6x1c0V`, `PRRT_kwDOVWDC_s6x1mim`, `PRRT_kwDOVWDC_s6x1mi4` | Implement `ClosureConditionEntry`, `ClosureConditionValidationResult`, `ValidateClosureConditions`, `LintClosureConditionsInDir`, `ScanOpenClosureConditions`, and `EvaluatePredecessorClosureComplete` (`TokenPredecessorClosureIncomplete = "PREDECESSOR_CLOSURE_INCOMPLETE"`) in `internal/gates/topology.go` and `internal/gates/closure_contract.go`, wire `EvaluatePredecessorClosureComplete` into `runGatePipelineTopology` (`internal/cli/cli.go:853–885` `pre_claim`) with CLI regression tests in `internal/cli/cli_test.go`, and normalize `docs/closure/170-S-162-F-post-merge-closure.md` (`id: "RA-2"`) in the same unit so the live-corpus `LintClosureConditionsInDir("docs/closure")` assertion passes in `220.001-T` | Unit 1 (`220.001-T`) |
| **R2** | `FD5BE5EA` (P2), `9DC3BFCF` (P6), `072B7DF6` (Item 6), `3B43CE5A`, `PRRT_kwDOVWDC_s6x1c0c`, `PRRT_kwDOVWDC_s6x1mi4` | Update `templates/skills/operational-closure/SKILL.md.tmpl`, `.github/skills/operational-closure/SKILL.md`, and `.gsd/harness-manifest.yaml` (refreshing `.github/skills/operational-closure/SKILL.md` checksum) for P2/P6 closure-condition schema (`condition`, `satisfied`, `evidence`, `owner`, `due_utc`, `attestation_evidence`, `escalation_path`, `backlog_item_id`), `merge_commit_sha` equality check, and carrying `linked_deliberation_disposition` + durable advisories into the closure checklist/summary | Unit 2 (`220.002-T`) |
| **R3** | `072B7DF6` (Items 1, 5), `5C870EB2` (Item 3), `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `E5951CCC`, `PRRT_kwDOVWDC_s6x1OIm`, `PRRT_kwDOVWDC_s6x1c0c` | Update `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, and `.gsd/harness-manifest.yaml` (refreshing `.github/skills/shipment-reconcile/SKILL.md` and `.github/policies/workflow-policies.md` checksums) for `file-lock` `LOCK_TOKEN` capture/release (`184EA051`), Post-Mode `HALT` ordering (`restore -> re-run mode post -> commit only on PROCEED`), INV-6/INV-11/P-009/D6/`selected_close_path` alignment, P-010 `Ship MUST NOT`/`Ship MAY` P2 open-closure-condition tracking carve-out (`PRRT_kwDOVWDC_s6x1OIm`), and `9D8C4949` / `AF0CC40E` / `46A985E5` / `E5951CCC` | Unit 3 (`220.003-T`) |
| **R4** | `FD5BE5EA` (P2), `PRRT_kwDOVWDC_s6x1OIm`, `PRRT_kwDOVWDC_s6x1c0c`, `072B7DF6` (Items 2, 4), `5C870EB2` (Items 1, 2), `FD85BC61`, `72676271` | Update `templates/agents/_ship.agent.md.tmpl`, re-align `.github/agents/_ship.agent.md`, and refresh `.gsd/harness-manifest.yaml` (`.github/agents/_ship.agent.md` checksum) for P2 open-condition backlog item creation + successor `blocks` edges AND the narrowly scoped P2 open-closure-condition tracking carve-out in the `## Role Boundary (NON-NEGOTIABLE)` `Backlog` row (`Allowed` + `Forbidden` columns), P-014 vs per-closure destructive `cascade-close` approval separation, P-018 PASS in dark mode (Steps 7b & 14), Closure Tasks `mode: post` + P-007 guard (`72676271`), restored Step 5 `Stash follow-up items` & `Source artifact cleanup` (zero `agent-intercom`), `7c.` sub-numbering, and resolved `softwaresalt/GSD` & `main` (`FD85BC61`) | Unit 4 (`220.004-T`) |
| **R5** | `E9595107` (P4), `3E1939FD` (P5), `PRRT_kwDOVWDC_s6x1c0V`, `PRRT_kwDOVWDC_s6x1c0c`, `072B7DF6` (Item 2.3), `5C870EB2` (Item 2), `F2D11D61` | Update `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `templates/agents/_stage.agent.md.tmpl`, and `.github/agents/_stage.agent.md` for Orchestrator Step 0 open-condition surfacing + dark-mode destructive `cascade-close` approval carve-out and Stage Step 5/5.5 predecessor open-condition check (wiring `blocks` edges onto each unresolved open-condition `backlog_item_id` in addition to the predecessor shipment), and refresh `.github/agents/_orchestrator.agent.md` and `.github/agents/_stage.agent.md` checksums in `.gsd/harness-manifest.yaml` | Unit 5 (`220.005-T`) |

## Implementation Units

### Unit 1 (`220.001-T`): Closure-Condition Schema Validator, Corpus Linter, Open-Condition Scanner, `pre_claim` Integration, and `170-S` Closure Frontmatter Normalization

* **Source Stash IDs**: `9DC3BFCF` (P6), `FD5BE5EA` (P2), `E9595107` (P4), `3E1939FD` (P5)
* **Size / Complexity**: `M` / `medium` (~1.75 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files Affected**:
  * `internal/gates/topology.go`
  * `internal/gates/closure_contract.go`
  * `internal/gates/gates_test.go`
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
  * `docs/closure/170-S-162-F-post-merge-closure.md`
* **Changes Required**:
  1. **`internal/gates/topology.go` & `internal/gates/closure_contract.go`**:
     - Define `TokenPredecessorClosureIncomplete = "PREDECESSOR_CLOSURE_INCOMPLETE"` and `strictUTCTimestampZRe = regexp.MustCompile("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\\.[0-9]{1,9})?Z$")` (enforcing P7 UTC `Z` timestamps on `due_utc`).
     - Define structured types in `internal/gates/topology.go`:
       - `ClosureConditionEntry`: `Condition string`, `Satisfied bool`, `Evidence string`, `Owner string`, `DueUTC string`, `AttestationEvidence string`, `EscalationPath string`, `BacklogItemID string`.
       - `ClosureConditionValidationResult`: `Passed bool`, `OpenCount int`, `SatisfiedCount int`, `Conditions []ClosureConditionEntry`, `Violations []string`.
       - `OpenClosureConditionSummary`: `File string`, `ShipmentID string`, `FeatureID string`, `Condition string`, `Owner string`, `DueUTC string`, `AttestationEvidence string`, `EscalationPath string`, `BacklogItemID string`, `Evidence string`.
     - Implement `ValidateClosureConditions(frontmatter map[string]any, requireGovernanceOnSatisfied bool) ClosureConditionValidationResult`:
       - When `closure_status != "READY_WITH_CONDITIONS"`, if `conditions` is absent or empty, return `Passed: true`.
       - When `closure_status == "READY_WITH_CONDITIONS"`:
         - Require `conditions` to be a non-empty list (`[]any`).
         - For each `conditions[i]`:
           - Require a mapping (`map[string]any`).
           - Require `condition` to be a non-empty string (if `condition` is absent and `!requireGovernanceOnSatisfied`, accept non-empty legacy `description` string only when all governance fields are also checked or report a violation if `condition` is missing).
           - Require `satisfied` to be a strict boolean (`bool`).
           - Require `evidence` to be a non-empty string.
           - **When `satisfied == false` (open condition) OR `requireGovernanceOnSatisfied == true`**:
             - Require `owner` to be a non-empty string.
             - Require `due_utc` to be a non-empty string matching `strictUTCTimestampZRe` (UTC `Z` ISO-8601).
             - Require `attestation_evidence` to be a non-empty string.
             - Require `escalation_path` to be a non-empty string.
           - When `satisfied == true` and `!requireGovernanceOnSatisfied`:
             - Allow `owner`, `due_utc`, `attestation_evidence`, and `escalation_path` to be omitted (preserving 100% backward compatibility with historical `satisfied: true` disclosure conditions in `docs/closure/*.md`), while validating `due_utc` against `strictUTCTimestampZRe` if `due_utc` is present and non-empty.
     - Update `ClosureArtifactComplete(frontmatter map[string]any) bool` in `internal/gates/closure_contract.go`:
       - In the `closureStatus == "READY_WITH_CONDITIONS"` branch, verify that every condition entry is a mapping with a non-empty `condition` (or legacy `description`), strict boolean `satisfied: true`, non-empty `evidence`, and (if `due_utc` is present) valid UTC `Z` format.
     - Implement `LintClosureConditionsInDir(closureDir string) ([]string, error)` and `ScanOpenClosureConditions(closureDir string) ([]OpenClosureConditionSummary, error)` in `internal/gates/topology.go`:
       - Deterministically scan all `.md` files in `closureDir` (sorted by filename), parse YAML frontmatter, validate `READY_WITH_CONDITIONS` entries via `ValidateClosureConditions(fm, false)`, and collect all open (`satisfied: false`) conditions into `[]OpenClosureConditionSummary`.
     - Implement `EvaluatePredecessorClosureComplete(workspace, shipmentID string) (passed bool, token, message string, err error)` in `internal/gates/topology.go` (`PRRT_kwDOVWDC_s6x1mim`, `PRRT_kwDOVWDC_s6x1c0V`):
       - Load the target shipment's `dependencies` from `.backlogit/queue/<shipmentID>.md` (or `.backlog/queue/<shipmentID>.md`), and inspect `docs/closure/*.md` (or configured `DOCS_CLOSURE`) for any predecessor shipment referenced in `dependencies` (as well as any unresolved non-terminal `backlog_item_id` dependency in `queue/`).
       - If any predecessor shipment's closure artifact fails `ClosureArtifactComplete(fm)` (for example `closure_status: READY_WITH_CONDITIONS` with any `satisfied: false` condition) OR any open condition's `backlog_item_id` dependency is still queued/active in `queue/`, return `false, TokenPredecessorClosureIncomplete, fmt.Sprintf("shipment %s blocked by incomplete predecessor closure: ...", shipmentID), nil`.
  2. **`internal/cli/cli.go` (`runGatePipelineTopology`, L853–885, `PRRT_kwDOVWDC_s6x1mim`)**:
     - When `phase == "pre_claim"` and `shipment != ""`, invoke `gates.EvaluatePredecessorClosureComplete(workspace, shipment)`.
     - When `!passed` (or `err != nil`), append `blockingCheck{"backlog_state", TokenPredecessorClosureIncomplete, msg}` to `blocking` and append `map[string]any{"name": "backlog_state", "status": "blocked", "token": TokenPredecessorClosureIncomplete, "message": msg}` to `checks` so `gsd gate pipeline-topology --phase pre_claim --shipment <id> --json` exits 1 with `status: "blocked"` and `token: "PREDECESSOR_CLOSURE_INCOMPLETE"`.
  3. **`docs/closure/170-S-162-F-post-merge-closure.md` (`PRRT_kwDOVWDC_s6x1mi4`)**:
     - Normalize `conditions[0]` (`id: "RA-2"`) in this same unit by adding `condition` (alongside existing `description` for continuity), `owner: "operator"`, `due_utc: "2026-10-28T00:00:00Z"`, `attestation_evidence: "Operator confirmation comment on 170-S or Stage follow-up deliberation"`, and `escalation_path: "Orchestrator Step 0 open closure-condition surfacing to operator"`, so `LintClosureConditionsInDir("docs/closure")` passes with zero violations when `220.001-T` runs its live-corpus test.
  4. **`internal/gates/gates_test.go` & `internal/cli/cli_test.go`**:
     - Add unit and CLI regression tests covering:
       - `ValidateClosureConditions` on `satisfied: true` historical entries (passes without `owner`/`due_utc`/`attestation_evidence`/`escalation_path`);
       - `ValidateClosureConditions` on `satisfied: false` open entries (passes when `condition`, `satisfied: false`, `evidence`, `owner`, `due_utc` ending in `Z`, `attestation_evidence`, `escalation_path` are all present; fails closed when any required field is missing or when `due_utc` uses a non-UTC offset like `-07:00`);
       - `LintClosureConditionsInDir` against the repository's live `docs/closure` directory (passing with 0 violations now that `170-S` is normalized in this unit) and synthetic fixtures;
       - `ScanOpenClosureConditions` returning structured open-condition summaries;
       - **Post-ship successor assembly & `pipeline-topology pre_claim` CLI regression test (`PRRT_kwDOVWDC_s6x1c0V`, `PRRT_kwDOVWDC_s6x1mim`)**: a successor shipment assembled *after* its predecessor has already shipped (`archived_status: shipped` in `archive/`) with an open (`satisfied: false`) closure condition and a non-terminal `backlog_item_id` task in `queue/` is blocked both in DAG readiness (via the `blocks` dependency onto the unresolved `backlog_item_id`) and in `gsd gate pipeline-topology --phase pre_claim --shipment <id> --json` (`status: "blocked"`, `token: "PREDECESSOR_CLOSURE_INCOMPLETE"`, `exit_code: 1`).
* **Acceptance Criteria**:
  * `ValidateClosureConditions`, `LintClosureConditionsInDir`, `ScanOpenClosureConditions`, and `EvaluatePredecessorClosureComplete` (plus the `runGatePipelineTopology` `pre_claim` CLI regression test) pass all positive and negative tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go`.
  * The live `docs/closure/*.md` corpus (including normalized `170-S-162-F-post-merge-closure.md` and all historical `satisfied: true` closure records) passes `LintClosureConditionsInDir("docs/closure")` with zero violations.
* **Verification**:
  * `go test -v ./internal/gates/... ./internal/cli/... -run "TestValidateClosureConditions|TestLintClosureConditions|TestScanOpenClosureConditions|TestPredecessorClosure|TestPipelineTopology"`

### Unit 2 (`220.002-T`): Operational-Closure Skill, Mirror, and Manifest Checksum Alignment

* **Source Stash IDs**: `FD5BE5EA` (P2), `9DC3BFCF` (P6), `072B7DF6` (Item 6 / `0606E72F`), `3B43CE5A`
* **Size / Complexity**: `M` / `medium` (~1.0 hour)
* **Harness Surface**: `harness-surface:none` (templates, installed mirror, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `220.001-T`
* **Files Affected**:
  * `templates/skills/operational-closure/SKILL.md.tmpl`
  * `.github/skills/operational-closure/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/skills/operational-closure/SKILL.md.tmpl` & `.github/skills/operational-closure/SKILL.md`**:
     - **Item 6 (`072B7DF6` / `0606E72F`)**: In Output (`Close-path keys (192-F)`), change `When the artifact also carries merge_commit, it must equal the record's merge_commit_sha.` to: `When the artifact carries merge_commit_sha (the canonical closure frontmatter key; or legacy merge_commit), it must equal the evidence record's merge_commit_sha.`
     - **P2 (`FD5BE5EA`) & P6 (`9DC3BFCF`) Closure-Condition Governance Contract**:
       - In Output (`Required frontmatter keys`) and Step 3 (`Record Readiness Status`), specify the mandatory schema for `conditions:` entries under `closure_status: READY_WITH_CONDITIONS`:
         - Every entry MUST be a mapping with `condition` (non-empty string), `satisfied` (literal boolean `true` or `false`), and `evidence` (non-empty string).
         - Whenever an entry is open (`satisfied: false`) — or carries a post-closure follow-up obligation — it MUST also declare `owner` (non-empty string), `due_utc` (ISO-8601 UTC timestamp ending in `Z`, e.g. `2026-11-05T00:00:00Z`), `attestation_evidence` (the exact attestation signal or artifact required to flip `satisfied: true`), `escalation_path` (the escalation route if `due_utc` expires or a successor shipment is blocked), and `backlog_item_id` (the first-class backlog task ID created by Ship for the open condition, wired with `blocks` edges from dependent successor shipments so DAG readiness reflects the open condition).
         - State explicitly that historical `satisfied: true` disclosure conditions remain valid with `condition`, `satisfied: true`, and `evidence`.
     - **`3B43CE5A` (`linked_deliberation_disposition` & durable advisories in closure checklist/summary)**:
       - In Step 2 (`Build the Closure Checklist` -> `Source artifact cleanup`), require the closure checklist/summary to carry the shipment's `linked_deliberation_disposition` record from `shipment-reconcile` (P-015 INV-12) together with any durable advisories it emitted (`ENGINE_SEMANTICS_UNVERIFIED`, `ENGINE_LINE_UNVERIFIED_ADVISORY`, `stranded_linked_deliberation`, `planning_error`) so those advisories are preserved in the canonical closure artifact rather than left only in `.backlogit/reconcile/`.
  2. **`.gsd/harness-manifest.yaml` (`PRRT_kwDOVWDC_s6x1c0c`)**:
     - Refresh the LF-normalized SHA-256 `checksum` for `.github/skills/operational-closure/SKILL.md` in `.gsd/harness-manifest.yaml` within this task (`PRRT_kwDOVWDC_s6x1c0c`) so the repository test suite passes before `220.002-T` is committed.
* **Acceptance Criteria**:
  * `templates/skills/operational-closure/SKILL.md.tmpl` and `.github/skills/operational-closure/SKILL.md` are in exact parity (modulo `{{DOCS_CLOSURE}}` -> `docs/closure` and `{{BACKLOG_DIRECTORY}}` -> `.backlogit`), with `.gsd/harness-manifest.yaml` checksum updated.
* **Verification**:
  * `go test -v ./internal/verifyworkspace/... ./internal/checkpoint/...`

### Unit 3 (`220.003-T`): `shipment-reconcile` Skill & `workflow-policies` Alignment (`LOCK_TOKEN`, Post-Mode `HALT` Order, INV-6/INV-11/P-009/D6)

* **Source Stash IDs**: `072B7DF6` (Items 1, 5), `5C870EB2` (Item 3), `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `E5951CCC`
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:none` (templates, installed mirrors, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `220.002-T`
* **Files Affected**:
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl`
  * `.github/skills/shipment-reconcile/SKILL.md`
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`file-lock` Token Ownership Contract Migration (`184EA051`) in `templates/skills/shipment-reconcile/SKILL.md.tmpl` & `.github/skills/shipment-reconcile/SKILL.md`**:
     - **Pre-Mode step 1 (`Acquire single-writer lock`)**: Specify invoking `scripts/acquire_lock.ps1 <filepath> [-WorkspaceRoot <path>]` / `scripts/acquire_lock.sh <filepath> [--workspace-root <path>]` on `{{BACKLOG_DIRECTORY}}/queue/{shipment_id}.md`, **capturing the stdout `LOCK_TOKEN=<token>` line into an in-memory variable only** (never echoing, re-printing, or writing the token to disk, per `file-lock`'s "Token exposure and safe handling" contract), and retaining `<token>` in memory across `pre` -> `safe-close` -> `post`.
     - **Pre-Mode step 7, Safe-Close intro, and Linked-Deliberation Disposition step 6**: Specify that any lock release on `HALT` or standalone completion passes `-Token <token>` (PowerShell) / `--token <token>` (Bash) (or `LOCK_TOKEN` in memory).
     - **Post-Mode step 6 (`Release lock`)**: Specify invoking `scripts/release_lock.ps1 <filepath> -Token <token> [-WorkspaceRoot <path>]` / `scripts/release_lock.sh <filepath> --token <token> [--workspace-root <path>]` with the token captured in Pre-Mode step 1. Distinguish the two outcomes: (a) if no lock file exists (already released), exit 0 with a warning; (b) if `release_lock` exits **non-zero** (ownership could not be verified — missing or non-matching token), treat it as a **refusal, NOT a warning**: do NOT reach for `-Force`/`--force` autonomously; surface the refusal (including the lock path, `agent`, `pid`, and age reported by `release_lock`) to the operator and HALT.
  2. **Post-Mode `HALT` Ordering (`072B7DF6` Item 1.1, `5C870EB2` Item 3.2) in `shipment-reconcile/SKILL.md(.tmpl)`**:
     - In Post-Mode step 5 (`Gate decision`), replace `On HALT: release the lock and report. Ship must restore archives before committing.` with the explicit mandatory sequence:
       `On HALT — restore archives: report the missing/deleted archive paths while keeping the lock held if in-session P-007 remediation proceeds; Ship MUST execute in strict order: (1) obtain fresh P-007 G1 operator approval and revalidate, then restore the exact approved archive paths, (2) re-run shipment-reconcile in mode: post, and (3) commit the backlog state ONLY when that mode: post re-run returns recommendation: PROCEED (releasing the lock via step 6 only after mode: post returns PROCEED or if the operator halts closure without restoring).`
  3. **Wording & Invariant Precision (`072B7DF6` Items 1.2–1.5 & 5, `9D8C4949`, `AF0CC40E`, `46A985E5`, `E5951CCC`) in `shipment-reconcile/SKILL.md(.tmpl)` and `workflow-policies.md(.tmpl)`**:
     - **`selected_close_path` <-> `pre_close.close_path_selection` (`072B7DF6` Item 1.3)**: In `shipment-reconcile` Step 0(c) (`Command routing (192-F)`), state the canonical key mapping once: the command's JSON output emits `selected_close_path` at top level, and the persisted evidence record mirrors it at `pre_close.close_path_selection` (`selected_close_path == pre_close.close_path_selection`); prose uses `selected_close_path` for the decision and `pre_close.close_path_selection` when naming the persisted evidence-record field.
     - **`D6` and `INV-12` anchors (`072B7DF6` Item 1.4)**: Define `D6` (the six-step approval-gated rollback sequence in Safe-Close step 6 and P-015 Violation Action) and `INV-12` (the Linked-Deliberation Disposition invariant in `### Linked-Deliberation Disposition (P-015 INV-12)` and the `P-015 Vocabulary and Invariant Summary`) at their first mentions in the Output / Behavioral Constraints sections.
     - **INV-6 wording & `9D8C4949` / `AF0CC40E`**:
       - In `workflow-policies.md(.tmpl)` P-015 item 7, replace `it satisfies precondition 1's coverage/root checks` with `it satisfies the INV-6 engine-inertness containment gate and qualifying-root-feature checks`.
       - In `shipment-reconcile/SKILL.md(.tmpl)` Step 0(c) and `workflow-policies.md(.tmpl)` INV-6 (`9D8C4949`), clarify that `Any out-of-manifest parent_id descendant id of a qualifying root-feature candidate that resolves to more than one record, whether torn across queue/ + archive/ or duplicated within a single root, fails closed and forces SAFE_CLOSE for that candidate` (whereas a torn or duplicate explicit manifest member halts earlier at Step 0(b) with `RECONCILE_FAIL_SNAPSHOT_AMBIGUOUS`).
       - In `shipment-reconcile/SKILL.md(.tmpl)` and `workflow-policies.md(.tmpl)` (`AF0CC40E`), ensure no passage describes an artifact as simultaneously "out of scope" and directed to be edited (clarifying that INV-12's single-artifact archival of a validated linked deliberation is a separately sanctioned post-gate step outside `closure_scope(S)`).
     - **Inline P-009 merge-commit reminder (`46A985E5`)**: In `workflow-policies.md(.tmpl)` P-015 (`Statement` / `Precondition`) and `shipment-reconcile/SKILL.md(.tmpl)` (`Inputs` `merge_commit_sha` / `When to Use`), add an explicit inline reminder that both the feature/chore PR merge producing `merge_commit_sha` and the subsequent post-merge closure PR merge MUST use a merge commit (`--merge`, two parents verified per **P-009**; squash and rebase are forbidden).
     - **P-015 INV-11 `selected` close-path wording (`E5951CCC`)**: In `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` P-015 INV-11, align `while the manifest is not cascade-eligible` to `while Step 0(c)'s **selected** close path is not CASCADE (classifier CASCADE with ENGINE_SEMANTICS_UNVERIFIED selects SAFE_CLOSE)`, matching `shipment-reconcile/SKILL.md(.tmpl)`'s INV-11 summary and Safe-Close step 8.
     - **P-010 Role-Boundary Carve-Out for P2 Open Closure-Condition Tracking Tasks (`PRRT_kwDOVWDC_s6x1OIm`)**: In `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` under `## P-010: Agent Role Boundary`:
       - In `Ship MUST NOT`, update `Create backlog items, create shipments, or update item planning fields (scope, acceptance criteria)` to `Create backlog items (except P2 open-closure-condition tracking tasks and successor blocks dependency edges created during post-merge operational closure for an open READY_WITH_CONDITIONS satisfied: false condition), create shipments, or update item planning fields (scope, acceptance criteria)`.
       - In `Ship MAY`, add `- Create a P2 open-closure-condition tracking task (backlogit_create_item with label closure-condition) and wire blocks dependency edges (backlogit_add_dependency) on dependent queued successor shipments strictly during post-merge operational closure when a shipment closes READY_WITH_CONDITIONS with an open (satisfied: false) condition; this is a closure-derived tracking obligation (modeled on the P-021 C5 capture-only carve-out), not general backlog decomposition`.
     - **Placeholder hygiene & manifest checksum refresh (`072B7DF6` Item 5, `PRRT_kwDOVWDC_s6x1c0c`)**: Confirm `backlogit archive {id}` uses single braces `{id}` and zero `{{id}}` placeholders exist in `.github/skills/shipment-reconcile/SKILL.md`, and refresh the LF-normalized SHA-256 `checksum` values in `.gsd/harness-manifest.yaml` for `.github/skills/shipment-reconcile/SKILL.md` and `.github/policies/workflow-policies.md` within this task (`PRRT_kwDOVWDC_s6x1c0c`).
* **Acceptance Criteria**:
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` are in exact parity after template variable resolution, and their `.gsd/harness-manifest.yaml` checksum is updated.
  * `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` are in exact parity after template variable resolution, and their `.gsd/harness-manifest.yaml` checksum is updated.
* **Verification**:
  * `go test -v ./internal/verifyworkspace/... ./internal/checkpoint/...`

### Unit 4 (`220.004-T`): Ship Agent Template & Installed Mirror Alignment (`_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md`)

* **Source Stash IDs**: `FD5BE5EA` (P2), `072B7DF6` (Items 2, 4), `5C870EB2` (Items 1, 2), `FD85BC61`, `72676271`
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:none` (agent template, installed mirror, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `220.002-T`, `220.003-T`
* **Files Affected**:
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **P-014 vs Per-Closure Destructive `cascade-close` Approval & P-018 Dark-Mode Enforcement (`072B7DF6` Item 2, `5C870EB2` Items 1–2) in `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md`**:
     - **Steps 7b and 14 (and mirror Step 4)**:
       - In Step 7b (`P-014 Local Review Readiness Gate`), clarify that in dark factory mode the **P-018 Copilot-Review Completion Gate (Step 7c)** still applies in full once Copilot is engaged (a Copilot `REVIEW_TIMEOUT`, `WAITING_FOR_REVIEW`, `UNRESOLVED_THREADS`, or `UNDISPOSITIONED_BODY_FINDINGS` verdict is a fail-closed merge block, never advisory); the shadow-review timeout/unavailability sentence applies only when Copilot is not engaged (`NOT_APPLICABLE` / `DISABLED`) or to non-Copilot optional shadow review.
       - In Step 14 (`P-014 Operator Approval Gate`), explicitly include **"`gsd gate copilot-review` (Step 7c, P-018) returned PASS (`SATISFIED` or `NOT_APPLICABLE`) for the current HEAD"** in the conditions required before a `DARK_MODE_ACTIVE` activation record can supply merge approval and emit `DARK_MODE_MERGE_AUTHORIZED`.
     - **Step 6 item 1.b (`Command routing (192-F, pointer only)`) and mirror Step 5 (`Closure Tasks`)**:
       - State explicitly that **a P-014 PR merge approval — including an operator `"merge approved"` message or a `DARK_MODE_ACTIVE` `merge_approval_pre_authorized: true` record — NEVER transfers to or satisfies the per-closure destructive approval for mutating `gsd shipment cascade-close`** (mirroring the closure-PR non-transfer rule). Unless the operator's activation contract or in-session instruction explicitly pre-authorizes the destructive `gsd shipment cascade-close` for the named shipment, Ship MUST ask for and obtain explicit per-closure operator approval before running the mutating `gsd shipment cascade-close`.
     - **Step 6 item 1.a (`072B7DF6` Item 4 / `9B7E94E9`)**:
       - Note explicitly in Step 6 item 1.a that because `backlogit` relocates a task to `{{BACKLOG_DIRECTORY}}/archive/` when it moves to `{{STATUS_DONE}}`, `mode: pre` (`expected_status: {{STATUS_DONE}}`) scans both `queue/` and `archive/` and classifies `done` archive-resident members as `matched` and `status: archived` members as `pre-archived` under the Member-Class Status Contract.
  2. **P2 Open Closure-Condition Backlog Item Creation, Successor `blocks` Wiring, and Role-Boundary Carve-Out (`FD5BE5EA`, `PRRT_kwDOVWDC_s6x1OIm`) in `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md`**:
     - **Role-Boundary Table Carve-Out (`## Role Boundary (NON-NEGOTIABLE)` -> `Backlog` row in `templates/agents/_ship.agent.md.tmpl:39` and `.github/agents/_ship.agent.md:48`)**:
       - Both Ship agent files currently forbid `Create backlog items` in the `Backlog` row's `Forbidden` column, which under `role-enforcement.instructions.md` fail-closed pre-mutation evaluation would trigger a P-010 halt on the first open condition before its tracking task or successor dependencies can be created.
       - Update the `Backlog` row in both `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md` (modeled directly on the existing P-021 C5 capture-only stash carve-out):
         - **Allowed column**: append `; create a P2 open-closure-condition tracking task ({{OP_CREATE_MCP}} / backlogit_create_item with artifact_type: "task", parent_id: {feature_id}, owner set to the condition's owner, and labels: "closure-condition,harness-surface:none", plus the two sizing update calls when features.sizing: true) and wire blocks dependency edges ({{OP_ADD_DEPENDENCY_MCP}} / backlogit_add_dependency) on dependent queued successor shipments strictly during post-merge operational closure when a shipment closes READY_WITH_CONDITIONS with an open (satisfied: false) condition`.
         - **Forbidden column**: qualify `Create backlog items` as `Create backlog items (except P2 open-closure-condition tracking tasks and successor blocks dependency edges created during post-merge operational closure for a READY_WITH_CONDITIONS satisfied: false condition), create shipments, ...`.
     - **Post-Merge Closure (`operational-closure` step and `Stash follow-up items` step)**:
       - When `operational-closure` records `closure_status: READY_WITH_CONDITIONS` with any **open (`satisfied: false`)** condition, Ship MUST:
         1. Ensure the condition entry in `{{DOCS_CLOSURE}}/{shipment_id}-{feature_id}-post-merge-closure.md` carries `condition`, `satisfied: false`, `evidence`, `owner`, `due_utc` (UTC `Z`), `attestation_evidence`, and `escalation_path`.
         2. Create a first-class backlog task (`{{OP_CREATE_MCP}}` / `backlogit_create_item` with `artifact_type: "task"`, `parent_id: {feature_id}`, `owner` set to the condition's `owner`, `labels: "closure-condition,harness-surface:none"`, followed by the two sizing update calls when `features.sizing: true`) whose description records `condition`, `owner`, `due_utc`, `attestation_evidence`, `escalation_path`, and the closure artifact path, and record the resulting `backlog_item_id` in the closure artifact's `conditions:` entry.
         3. Query any queued successor shipments that depend on `{shipment_id}` and ensure an explicit `blocks` edge (`{{OP_ADD_DEPENDENCY_MCP}}` / `backlogit_add_dependency`) links the open condition / predecessor shipment so DAG readiness and `pre_claim` (`PREDECESSOR_CLOSURE_INCOMPLETE`) reflect the open condition until attested.
  3. **Full Re-Alignment of `.github/agents/_ship.agent.md` Closure Tasks & Step 4/5 Items (`FD85BC61`, `72676271`)**:
     - **Closure Tasks `mode: pre` / `mode: safe-close` / P-007 guard / `mode: post` (`72676271`)**:
       - Structure `.github/agents/_ship.agent.md` Step 5 (`Closure Tasks`) item 2 into explicit sub-steps `2.a` (`mode: pre` with `expected_status: done`), `2.b` (`mode: safe-close` / `gsd shipment cascade-close` + INV-12 Linked-Deliberation Disposition), `2.c` (`Verify archive integrity (P-007)`: `git status -- ".backlogit/archive/"` with G1-G9 live operator approval, revalidation, and pathspec-scoped `git restore`), `2.d` (`Post-archive reconciliation`: invoke `shipment-reconcile` in `mode: post` after `DISPOSITION_COMPLETE`, and on `HALT — restore archives` execute `restore -> re-run mode: post -> commit only on PROCEED`), and `2.e` (`git add .backlogit/` + `git commit -m "chore: archive {shipment_id} backlog artifacts"` only after `CLOSED` + `DISPOSITION_COMPLETE` + `PROCEED`).
     - **Restored Step 4/5 items, sub-numbering, and resolved placeholders (`FD85BC61`)**:
       - In `.github/agents/_ship.agent.md` Step 4 (`PR Lifecycle`), fix the duplicate `4.` numbering (`4a.` P-014 Local Review Readiness Gate, `4b.` / `7c.` P-018 Copilot-Review Completion Gate with `--repo softwaresalt/GSD` instead of `<owner/name>`, `4c.` Runtime validator handoff, `5.` Operational closure handoff, `5a.` **Stash follow-up items**, `6.` Operator approval gate, `7.` Pre-merge strategy guardrail P-009, `8.` Last-mile gate re-check & merge, `9.` Dark-mode merge/admin fallback state machine).
       - In `.github/agents/_ship.agent.md` Step 5 (`Closure Tasks`), include **Stash follow-up items** (plus P2 open closure-condition backlog item creation) and **Source artifact cleanup** (retiring `custom_fields.source_stash_id` via `backlogit_stash_archive` and recording `custom_fields.source_deliberation_id` outcomes from `linked_deliberation_disposition` in the closure artifact's `Source artifact cleanup` section, with `[SHIP] Source artifacts archived: {stash_count} stash, {delib_count} deliberations` reported in session output — **zero `agent-intercom` references**).
       - Resolve the remaining literal `{{DEFAULT_BRANCH}}` on `.github/agents/_ship.agent.md` item 9 (`Return to the default branch`) to `main`.
       - Refresh the LF-normalized SHA-256 `checksum` for `.github/agents/_ship.agent.md` in `.gsd/harness-manifest.yaml` within this task (`PRRT_kwDOVWDC_s6x1c0c`) so `TestManifestReportsNoDriftForActivatedSurfaces` (`internal/checkpoint/activation_test.go:317–349`) passes when `build-feature` runs the full suite before committing `220.004-T`.
* **Acceptance Criteria**:
  * `.github/agents/_ship.agent.md` contains zero unresolved `{{...}}` placeholders (outside the single quoted comment `# No {{VARIABLE}} placeholders remain in resolved output` on L86) and zero `agent-intercom` references, and its `.gsd/harness-manifest.yaml` checksum is updated.
  * `.github/agents/_ship.agent.md` Closure Tasks explicitly require `mode: pre` -> `mode: safe-close` -> P-007 archive-integrity guard -> `mode: post` (`restore -> re-run mode: post -> commit only on PROCEED`), plus `Stash follow-up items` and `Source artifact cleanup`.
* **Verification**:
  * `go test -v ./internal/verifyworkspace/... ./internal/checkpoint/...`

### Unit 5 (`220.005-T`): Orchestrator Step 0 Open-Condition Surfacing, Stage Step 5.5 Predecessor Check, and Manifest Checksum Refresh

* **Source Stash IDs**: `E9595107` (P4), `3E1939FD` (P5), `072B7DF6` (Item 2.3), `5C870EB2` (Item 2), `F2D11D61`
* **Size / Complexity**: `M` / `low` (~1.0 hour)
* **Harness Surface**: `harness-surface:none` (agent templates, installed mirrors, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `220.001-T`, `220.002-T`, `220.003-T`, `220.004-T`
* **Files Affected**:
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **Orchestrator (`templates/agents/_orchestrator.agent.md.tmpl` & `.github/agents/_orchestrator.agent.md`)**:
     - **P4 (`E9595107`) — Step 0 Open Closure-Condition Surfacing**:
       - Add step `2c. Open closure-condition scan (READY_WITH_CONDITIONS surfacing)` in Step 0 (`State Assessment`): scan `{{DOCS_CLOSURE}}/*.md` (`docs/closure/*.md` in mirror) for closure artifacts declaring `closure_status: READY_WITH_CONDITIONS` with one or more open (`satisfied: false`) conditions. For each open condition, surface its `shipment_id`, `feature_id`, `condition` summary, `owner`, `due_utc`, computed **UTC age** (and whether `due_utc` is overdue), `backlog_item_id` (if recorded), and **blocked successor shipments** (every queued shipment with a direct or transitive `blocks` dependency on `{shipment_id}` or `backlog_item_id`).
       - Add `- Open closure conditions (READY_WITH_CONDITIONS): {shipment_id (owner={owner}, age={utc_age}, due={due_utc}, item={backlog_item_id}, blocked_successors=[{ids}]), ... | none}` to the `ORCHESTRATOR STATE:` summary block in Step 0 item 5.
     - **Dark-Mode Autonomy Carve-Out (`072B7DF6` Item 2.3, `5C870EB2` Item 2)**:
       - In the Dark Factory Mode section (`Do not stop for routine coordination decisions while the operator is AFK...`), state explicitly that **per-closure destructive approval for mutating `gsd shipment cascade-close` is NEVER a routine coordination decision**: neither P-014 `merge_approval_pre_authorized` nor general dark-mode autonomy satisfies it unless destructive `cascade-close` is explicitly pre-authorized in the operator's activation contract for the named scope.
  2. **Stage (`templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md`)**:
     - **P5 (`3E1939FD`, `PRRT_kwDOVWDC_s6x1c0V`) — Step 5 / Step 5.5 Predecessor Open Closure-Condition Check**:
       - In Step 5.5 (`templates/agents/_stage.agent.md.tmpl`) and Step 5 (`.github/agents/_stage.agent.md`), add a mandatory **Predecessor open closure-condition check** when assembling a shipment: inspect `{{DOCS_CLOSURE}}/*.md` (`docs/closure/*.md` in mirror) for any predecessor shipment in the new shipment's dependency chain whose closure artifact has `closure_status: READY_WITH_CONDITIONS` with any open (`satisfied: false`) condition. When found: (a) surface `PREDECESSOR_OPEN_CLOSURE_CONDITION: {predecessor_shipment_id} — owner={owner}, due_utc={due_utc}, backlog_item_id={id}` in the Stage session output; (b) wire an explicit `blocks` dependency from the newly assembled shipment onto **each unresolved open-condition `backlog_item_id`** (`backlogit_add_dependency(item_id=new_shipment_id, depends_on=backlog_item_id, dep_type="blocks")`) in addition to the predecessor shipment edge (because a `blocks` edge onto an already-shipped predecessor shipment alone is already satisfied once the predecessor is archived as `shipped`, whereas the open condition's `backlog_item_id` remains non-terminal in `queue/`; never apply `dag-root`); and (c) record the open predecessor condition in the Stage session summary so the operator and Orchestrator see why the shipment is queued behind an unattested predecessor condition.
  3. **`.gsd/harness-manifest.yaml` (`PRRT_kwDOVWDC_s6x1c0c`)**:
     - Recompute and update the LF-normalized SHA-256 `checksum` (and append provenance notes) for the two agent mirrors modified in this task (`.github/agents/_orchestrator.agent.md` and `.github/agents/_stage.agent.md`), and verify that all six manifest-tracked mirrors modified across `220.002-T`..`220.005-T` have zero checksum drift.
* **Acceptance Criteria**:
  * `.\gsd.exe verify-workspace --workspace . --json` exits 0 with 0 blockers and 0 `user-modified` checksum drift across all manifest-tracked artifacts.
  * `go test ./...` passes across the entire repository.
* **Verification**:
  * `.\gsd.exe verify-workspace --workspace . --json`
  * `go test ./...`

## Plan Hardening (`P-006`)

Because this plan modifies closure-evidence gates in `internal/gates/`, the workflow policy registry (`workflow-policies.md`), two core skills (`shipment-reconcile`, `operational-closure`), all three pipeline agents (`_ship`, `_orchestrator`, `_stage`), and `.gsd/harness-manifest.yaml`, `requires_plan_hardening: "yes"` applies. Pre-mortem failure modes and embedded mitigations:

* **FM-1 (Breaking historical `READY_WITH_CONDITIONS` closure records in `docs/closure/*.md`, `PRRT_kwDOVWDC_s6x1mi4`)**:
  * *Risk*: Nine committed closure artifacts in `docs/closure/` (`178-S`, `180-S`, `185-S`, `186-S`, `220-S`, `221-S`, `222-S`, `223-S`, `224-S`) carry `closure_status: "READY_WITH_CONDITIONS"` with `satisfied: true` disclosure conditions that have `condition`, `satisfied: true`, and `evidence`, but do not have `owner`, `due_utc`, `attestation_evidence`, or `escalation_path`. Furthermore, `docs/closure/170-S-162-F-post-merge-closure.md` has an open (`satisfied: false`) condition `id: "RA-2"` that would fail a live-corpus `LintClosureConditionsInDir("docs/closure")` test in Unit 1 if its normalization were deferred to Unit 2.
  * *Mitigation (embedded in Unit 1)*: `ValidateClosureConditions(fm, false)` and `ClosureArtifactComplete(fm)` require `owner`, `due_utc` (UTC `Z`), `attestation_evidence`, and `escalation_path` whenever a condition is **open (`satisfied: false`)** (or when `requireGovernanceOnSatisfied == true` for strict linting of newly authored obligations), while preserving 100% compatibility for `satisfied: true` entries carrying `condition` and `evidence`. And `docs/closure/170-S-162-F-post-merge-closure.md` is normalized in Unit 1 (`220.001-T`) alongside the live-corpus `LintClosureConditionsInDir("docs/closure")` test so Unit 1 passes cleanly on its own commit.
* **FM-2 (Re-introducing retired `agent-intercom` references while aligning `_ship.agent.md` or `072B7DF6` / `5C870EB2`)**:
  * *Risk*: `FD85BC61` was captured before `216-S` removed `agent-intercom`, and `072B7DF6` / `5C870EB2` originated in the `intercom` (formerly `intercom-go`) workspace. Copying stale broadcast text would violate the 216-S removal tests (`internal/verifyworkspace/`).
  * *Mitigation (embedded in Units 3, 4, 5)*: All changes in Units 2–5 use session-output reporting exclusively, contain zero `agent-intercom` tokens, and use `intercom` (noting `formerly intercom-go` only for historical filenames).
* **FM-3 (Existing contract tests in `internal/verifyworkspace/` pinning exact substrings in `_ship.agent.md`, `_stage.agent.md`, `shipment-reconcile/SKILL.md`, or `workflow-policies.md`)**:
  * *Risk*: Tests in `internal/verifyworkspace/` (such as `operation_substrate_contract_test.go`, `stage_harvest_surface_contract_test.go`, `shipment_documentation_audit_contract_test.go`, `review_pattern_learning_contract_test.go`, `carryforward_test.go`, `verify_test.go`) assert specific substrings and marker blocks (`<!-- member-class-status-contract:BEGIN/END -->`, `<!-- cascade-close-routing:BEGIN/END -->`, `<!-- checkpoint-producer: ... -->`).
  * *Mitigation (embedded in Units 2–5)*: All marker blocks and pinned contract sentences are preserved intact; additions and refinements are made within or alongside existing sections without disturbing any pinned marker or substring, and verified with `go test ./internal/verifyworkspace/...`.
* **FM-4 (CRLF vs LF SHA-256 checksum mismatch and per-task manifest drift in `.gsd/harness-manifest.yaml`, `PRRT_kwDOVWDC_s6x1c0c`)**:
  * *Risk*: On Windows, computing SHA-256 over a CRLF working file when `.gitattributes` or git index normalizes to LF causes `verify-workspace` `checksum_scan` or `RENDER_MISMATCH` failures; furthermore, deferring `.gsd/harness-manifest.yaml` checksum updates to Unit 5 would cause `TestManifestReportsNoDriftForActivatedSurfaces` (`internal/checkpoint/activation_test.go:317–349`) to fail when `build-feature` runs `go test ./...` before committing Units 2, 3, or 4.
  * *Mitigation (embedded in Units 2–5)*: Each unit (`220.002-T`, `220.003-T`, `220.004-T`, and `220.005-T`) includes `.gsd/harness-manifest.yaml` in its own File Budget, writes all modified `.github/` mirror files with LF line endings, and refreshes the `.gsd/harness-manifest.yaml` checksums for the mirrors modified in that unit before committing.

## Dependency Graph & Execution Order

* `220.001-T` (Unit 1: Closure-Condition Schema Validator, Corpus Linter, and Open-Condition Scanner in `internal/gates/`) — root task, no dependencies (`harness-surface:harness-architect`).
* `220.002-T` (Unit 2: Operational-Closure Skill, Mirror, and `170-S` Closure Frontmatter Alignment) — depends on `220.001-T` (`harness-surface:none`).
* `220.003-T` (Unit 3: `shipment-reconcile` Skill & `workflow-policies` Alignment) — depends on `220.002-T` (`harness-surface:none`).
* `220.004-T` (Unit 4: Ship Agent Template & Installed Mirror Alignment) — depends on `220.002-T` and `220.003-T` (`harness-surface:none`).
* `220.005-T` (Unit 5: Orchestrator Step 0 Open-Condition Surfacing, Stage Step 5.5 Predecessor Check, and Manifest Checksum Refresh) — depends on `220.001-T`, `220.002-T`, `220.003-T`, `220.004-T` (`harness-surface:none`).
