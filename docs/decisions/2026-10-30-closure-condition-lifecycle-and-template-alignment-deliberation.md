---
title: "Deliberation: Closure-Condition Lifecycle & Core gsd Ship/Reconcile Template Alignment"
description: "Stage deliberation (P-021 C5/C6) for stash entries FD5BE5EA, E9595107, 3E1939FD, 9DC3BFCF, F2D11D61, 072B7DF6, 5C870EB2, FD85BC61, 72676271, 184EA051, AF0CC40E, 46A985E5, 9D8C4949, 3B43CE5A, and E5951CCC into Feature 220-F / Shipment 227-S"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "FD5BE5EA"
  - "E9595107"
  - "3E1939FD"
  - "9DC3BFCF"
  - "F2D11D61"
  - "072B7DF6"
  - "5C870EB2"
  - "FD85BC61"
  - "72676271"
  - "184EA051"
  - "AF0CC40E"
  - "46A985E5"
  - "9D8C4949"
  - "3B43CE5A"
  - "E5951CCC"
requires_plan_hardening: "yes"
---

# Deliberation: Closure-Condition Lifecycle & Core `gsd` Ship/Reconcile Template Alignment (`227-S` / `220-F`)

## 1. Problem Frame

Batch 3 of 4 (`CAP-1`) unifies two closely coupled domains across `gsd`'s closure gates (`internal/gates/`), core agent/skill/policy templates (`templates/`), and dogfood installed mirrors (`.github/`):

1. **Closure-Condition Lifecycle (`FD5BE5EA` P2, `E9595107` P4, `3E1939FD` P5, `9DC3BFCF` P6, paired with `F2D11D61` / `docs/design-docs/2026-10-07-gsd-requirements-carryover.md`)**:
   - The `pipeline-topology` and `closure-evidence` gates already reject successor claim (`PREDECESSOR_CLOSURE_INCOMPLETE` / `frontmatter_predicate`) when a predecessor shipment's closure artifact in `docs/closure/` is `READY_WITH_CONDITIONS` with an unsatisfied condition (`satisfied: false`), and accept it when every `conditions:` entry is a mapping with `satisfied: true` and non-empty `evidence`.
   - However, open (`satisfied: false`) closure conditions are not yet modeled as first-class backlog items with `owner`, `due_utc` (UTC ISO-8601 `Z`), `attestation_evidence`, and `escalation_path` plus `blocks` edges from dependent successor shipments (`FD5BE5EA` P2); are not enforced/linted for required governance metadata in `internal/gates/` and `operational-closure` (`9DC3BFCF` P6); are not surfaced at session start with owner, UTC age, and blocked successors in the Orchestrator (`E9595107` P4); and are not checked against predecessor shipments during Stage Step 5.5 shipment assembly (`3E1939FD` P5).
   - Completing P2, P4, P5, and P6 fulfills the remaining deferred prevention rows in `docs/design-docs/2026-10-07-gsd-requirements-carryover.md`, allowing the pairing tracker `F2D11D61` to be retired alongside them.

2. **Core `gsd` Ship, Orchestrator, Reconcile, Policy, and Closure Template/Mirror Alignment (`072B7DF6`, `5C870EB2`, `FD85BC61`, `72676271`, `184EA051`, plus overlapping medium entries `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, `E5951CCC`)**:
   - **Operator Directives (NON-NEGOTIABLE)**:
     1. The upstream dogfooding workspace formerly referred to as `intercom-go` in `072B7DF6` and `5C870EB2` is now called **`intercom`**. All new artifacts use `intercom` (noting `formerly intercom-go` only where citing historical file paths such as `docs/design-docs/2026-10-15-gsd-upstream-issue-request.md` and `docs/design-docs/2026-10-17-upstream-gsd-cascade-close-approval-issue.md`).
     2. `agent-intercom` was permanently removed from `gsd` in `216-S`. Zero `agent-intercom` capability packs, templates, variables, or broadcast references may be re-introduced; `072B7DF6` and `5C870EB2` are strictly generic `gsd` core template/mirror fixes, and `FD85BC61` strips the stale `agent-intercom` mention while aligning `.github/agents/_ship.agent.md`.
   - **Approval & P-018 Wording Alignment (`072B7DF6` Item 2, `5C870EB2` Items 1–2)**:
     - Explicitly separate P-014 PR merge approval (including `"merge approved"` messages and `DARK_MODE_ACTIVE` `merge_approval_pre_authorized: true`) from per-closure destructive approval for mutating `gsd shipment cascade-close` in `_ship.agent.md(.tmpl)` (Step 6 item 1.b / Closure Tasks) and `_orchestrator.agent.md(.tmpl)` (Dark Factory Mode autonomy carve-out).
     - Clarify in `_ship.agent.md(.tmpl)` Steps 7b and 14 (and mirror Step 4) that the P-018 Copilot-Review Completion Gate applies in full in dark factory mode once Copilot is engaged (shadow-review timeout is advisory only when Copilot is not engaged), and include P-018 PASS (`SATISFIED` or `NOT_APPLICABLE`) in the Step 14 dark-mode approval checklist.
   - **Reconcile & Policy Contract Alignment (`072B7DF6` Items 1 & 4–5, `5C870EB2` Items 3–4, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `E5951CCC`)**:
     - Order `shipment-reconcile` Post-Mode `HALT — restore archives` explicitly as: **(1) restore approved archive paths (under P-007 G1 approval + revalidation), (2) re-run `shipment-reconcile` in `mode: post`, and (3) commit backlog state only on `PROCEED`**.
     - Migrate `shipment-reconcile/SKILL.md(.tmpl)` `file-lock` caller protocol (`184EA051`) to capture `LOCK_TOKEN=<token>` into an in-memory variable at Pre-Mode step 1, retain it across `pre` -> `safe-close` -> `post`, pass `-Token <token>` / `--token <token>` on release in Post-Mode step 6 (and on any `HALT` release), and treat a non-zero release exit (ownership unverified) as an operator-surfaced refusal/HALT rather than a harmless warning or autonomous `--force`.
     - State the `selected_close_path` (CLI JSON output) <-> `pre_close.close_path_selection` (persisted evidence record) key mapping once in Step 0(c); define `D6` and `INV-12` anchors at first mention; clarify in Step 0(c) and P-015 INV-6 (`9D8C4949`) that an ambiguous/torn out-of-manifest `parent_id` descendant ID of a qualifying root-feature candidate forces `SAFE_CLOSE` for that candidate (whereas a torn/ambiguous explicit manifest member halts at Step 0(b) with `RECONCILE_FAIL_SNAPSHOT_AMBIGUOUS`); align P-015 item 7 and `shipment-reconcile` with INV-6 engine-inertness wording (`072B7DF6` Item 1.2) and reconcile any residual "out of scope" wording (`AF0CC40E`); add an inline P-009 merge-commit reminder to P-015 and `shipment-reconcile` (`46A985E5`); and align P-015 INV-11 in `workflow-policies.md(.tmpl)` with `shipment-reconcile` so `RECONCILE_FAIL_NO_SAFE_RECORD_TRANSITION` keys on Step 0(c)'s **selected** close path not being `CASCADE` (`E5951CCC`).
   - **Operational-Closure Alignment (`072B7DF6` Item 6, `3B43CE5A`)**:
     - Fix `operational-closure/SKILL.md(.tmpl)` Output (`close_path` and `close_evidence` bullet) to compare the closure artifact's canonical `merge_commit_sha` (and legacy `merge_commit` if present) to the evidence record's `merge_commit_sha` (`0606E72F` / `072B7DF6` Item 6).
     - Teach `operational-closure/SKILL.md(.tmpl)` Step 2 (`Source artifact cleanup` / summary) to carry the `shipment-reconcile` `linked_deliberation_disposition` record and its durable advisories (`ENGINE_SEMANTICS_UNVERIFIED`, `ENGINE_LINE_UNVERIFIED_ADVISORY`, `stranded_linked_deliberation`, `planning_error`) into the closure checklist/summary (`3B43CE5A`).
   - **Ship Mirror Alignment (`FD85BC61`, `72676271`)**:
     - Re-align `.github/agents/_ship.agent.md` with `templates/agents/_ship.agent.md.tmpl` so Closure Tasks explicitly invoke `shipment-reconcile` in `mode: pre`, `mode: safe-close`, P-007 archive-integrity verification (`git status -- ".backlogit/archive/"`), and `mode: post` (with P-007 G1 restore -> re-run `mode: post` -> commit only on `PROCEED`, `72676271`), restore dropped PR-lifecycle and post-merge `Stash follow-up items` and `Source artifact cleanup` steps (without any retired `agent-intercom` broadcast!), restore `7c.` sub-numbering, and resolve `<owner/name>` to `softwaresalt/GSD` and `{{DEFAULT_BRANCH}}` to `main` (`FD85BC61`).

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Source Ref |
|---|---|---|---|---|---|---|
| `FD5BE5EA` | `feature` / `high` | `N/A` (carryover P2) | `N/A` | `backlogit 153-S/154-S` | `backlogit #482` | `backlogit stash 23D47703` (`docs/design-docs/2026-10-07-gsd-requirements-carryover.md`) |
| `E9595107` | `task` / `medium` | `N/A` (carryover P4) | `N/A` | `backlogit 153-S/154-S` | `backlogit #482` | `backlogit stash EB95F5F7` (`docs/design-docs/2026-10-07-gsd-requirements-carryover.md`) |
| `3E1939FD` | `task` / `medium` | `N/A` (carryover P5) | `N/A` | `backlogit 153-S/154-S` | `backlogit #482` | `backlogit stash 43BB6B88` (`docs/design-docs/2026-10-07-gsd-requirements-carryover.md`) |
| `9DC3BFCF` | `task` / `medium` | `N/A` (carryover P6) | `N/A` | `backlogit 153-S/154-S` | `backlogit #482` | `backlogit stash 8664E2A1` (`docs/design-docs/2026-10-07-gsd-requirements-carryover.md`) |
| `F2D11D61` | `task` / `high` | `N/A` (pairing doc) | `N/A` | `backlogit 153-S/154-S` | `backlogit #482` | `docs/design-docs/2026-10-07-gsd-requirements-carryover.md` |
| `072B7DF6` | `feature` / `high` | `N/A` (`intercom` upstream) | `N/A` | `intercom 043-S` | `N/A` | `intercom` (formerly `intercom-go`) stash `40BCCD69`, `F2759510`, `8E1E2D80`, `724FA2FB`, `9B7E94E9`, `D5D103A1`, `0606E72F` (`docs/design-docs/2026-10-15-gsd-upstream-issue-request.md`) |
| `5C870EB2` | `feature` / `high` | `N/A` (`intercom` upstream) | `N/A` | `intercom 043-S` | `N/A` | `intercom` (formerly `intercom-go`) stash `40BCCD69`, `004-DL`, `005-DL`, `724FA2FB` (`docs/design-docs/2026-10-17-upstream-gsd-cascade-close-approval-issue.md`) |
| `FD85BC61` | `task` / `high` | `201.007-T` | `201-F` | `208-S` | `#511` (`d89125d0`, reconciled) | `N/A` (pre-PR local review finding) |
| `72676271` | `bug` / `high` | `154.002-T` | `154-F` | `162-S` | `#446` | `PRRT_kwDORzpWpM6hulPI` (Copilot review round 6) |
| `184EA051` | `bug` / `high` | `153.002-T` | `153-F` | `161-S` | `#444` | `PRRT_kwDORzpWpM6hZHqR` (Copilot review round 4) |
| `AF0CC40E` | `bug` / `medium` | `166.003-T`..`166.005-T` | `166-F` | `174-S` | `#454` (`d8615e9d`, reconciled) | `N/A` (pre-PR local Constitution Reviewer finding at HEAD `6217f2dc`) |
| `46A985E5` | `task` / `medium` | `166.003-T`..`166.005-T` | `166-F` | `174-S` | `#454` (`d8615e9d`, reconciled) | `N/A` (pre-PR local Constitution Reviewer finding at HEAD `6217f2dc`) |
| `9D8C4949` | `task` / `medium` | `166.004-T`, `166.005-T` | `166-F` | `174-S` | `#454` (`d8615e9d`, reconciled) | `N/A` (pre-PR local Constitution Reviewer finding at HEAD `6217f2dc`) |
| `3B43CE5A` | `task` / `medium` | `200.004-T` | `200-F` | `206-S` | `#477` (`fa9eaa9a`, reconciled) | `N/A` (pre-PR local multi-persona review at HEAD `c3687667`) |
| `E5951CCC` | `bug` / `medium` | `200.007-T` | `200-F` | `206-S` | `#477` (`fa9eaa9a`, reconciled) | `N/A` (pre-PR local multi-persona review at HEAD `c3687667`) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across all 348 active entries in `.backlogit/stash.jsonl`:

* **Consolidated overlapping entries**:
  * `072B7DF6` and `5C870EB2` capture the same upstream `intercom` (formerly `intercom-go`) template defects (`F2759510`, `8E1E2D80`, `724FA2FB`, `9B7E94E9`, `D5D103A1`, `0606E72F`) across two companion design documents (`2026-10-15-gsd-upstream-issue-request.md` and `2026-10-17-upstream-gsd-cascade-close-approval-issue.md`); both are deliberated together and harvested into `220-F` / `227-S`, then archived via `backlogit_stash_archive` in Step 5.6.
  * `FD5BE5EA` (P2), `E9595107` (P4), `3E1939FD` (P5), `9DC3BFCF` (P6), and `F2D11D61` (the paired requirements carryover doc tracker) form the complete remaining closure-condition carryover cluster from `docs/design-docs/2026-10-07-gsd-requirements-carryover.md` (with P1, P3, P7, and R1 already staged in `209-S`, `211-S`, and `212-S`). All five are harvested into `220-F` / `227-S` and archived via `backlogit_stash_archive` in Step 5.6.
  * `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, and `E5951CCC` were identified during the scan as same-file medium-priority deferred expansions touching `templates/skills/shipment-reconcile/SKILL.md.tmpl` (+ mirror), `templates/skills/operational-closure/SKILL.md.tmpl` (+ mirror), and `templates/policies/workflow-policies.md.tmpl` (+ mirror); all five are folded into `220-F` / `227-S` and archived via `backlogit_stash_archive` in Step 5.6.
* **Clean duplicate scan on all 8 P-021 C2 deferred-scope-expansion entries (`FD85BC61`, `72676271`, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, `E5951CCC`)**:
  * Zero duplicate active stash entries exist for any of these eight expansions (`CLEAN DUPLICATE SCAN` recorded on each).
  * Candidate entries mentioned in `FD5BE5EA` (`34AAF1C7`, `808BAB5E`, `3B67029C`, `2940EA5F`, `C327A8DE`) and adjacent entries (`4C0126A5`, `1F13DF5E`, `D79EA53A`) were inspected in full and confirmed distinct (left active in stash for their own Stage cycles).

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Inspected Ship-owned closure and compound records for every deferred-scope-expansion entry carrying `N/A` in any source-ref field and updated the entries in place via `backlogit_stash_edit`:

* **`FD85BC61`**: Reconciled `PR: N/A` to **`PR #511`** (commit `d89125d0`) from `docs/compound/2026-10-10-operator-staged-config-carry-forward-and-route-pin-cascade.md` and updated `FD85BC61` in place via `backlogit_stash_edit`. `review-thread: N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local review finding").
* **`AF0CC40E`, `46A985E5`, `9D8C4949`**: Reconciled `PR: N/A` to **`PR #454`** (merge commit `d8615e9d5eb93a1d1616a735ca1433236868bee1`) from `docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md` and updated all three entries in place via `backlogit_stash_edit`. `review-thread: N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local Constitution Reviewer finding").
* **`3B43CE5A`, `E5951CCC`**: Reconciled `PR: N/A` to **`PR #477`** (merge commit `fa9eaa9a`) from `docs/decisions/2026-10-30-cascade-close-engine-probe-and-registry-deliberation.md` and updated both entries in place via `backlogit_stash_edit`. `review-thread: N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local multi-persona review").
* **`72676271` & `184EA051`**: Both entries already carried complete concrete source refs (`PR #446` / `PRRT_kwDORzpWpM6hulPI` and `PR #444` / `PRRT_kwDORzpWpM6hZHqR`); reconciliation is an idempotent no-op.

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md` (`confidence: high`)**:
   - Documents the INV-6 narrowing to the `parent_id` descendant set (`out_of_manifest_descendant_ids`), the requirement to keep `.github/skills/shipment-reconcile/SKILL.md` and `templates/skills/shipment-reconcile/SKILL.md.tmpl` at byte-for-byte parity (modulo resolved `{{VARIABLE}}` placeholders), and the rule that skill procedure edits require manifest checksum refreshes computed over LF-normalized bytes.
2. **`docs/compound/2026-10-10-operator-staged-config-carry-forward-and-route-pin-cascade.md` (`confidence: high`)**:
   - Documents the `208-S` route-pin cascade and explains why `.github/agents/_ship.agent.md` was updated by section in `208-S`, leaving the full step-structure alignment to `FD85BC61`.

## 4. Options Considered & Chosen Direction

### 4.1 Decision D1 — Closure-Condition Governance Schema, Validator, and Backward Compatibility (`9DC3BFCF` P6, `FD5BE5EA` P2)

* **Option A (Chosen — Backward-compatible governance validator + open-condition scanner in `internal/gates/`)**:
  * Extend `internal/gates/closure_contract.go` and `internal/gates/topology.go` with a deterministic closure-condition validator (`ValidateClosureConditions(frontmatter map[string]any)` / `LintClosureConditionsInDir(closureDir string)`) and open-condition scanner (`ScanOpenClosureConditions(closureDir string)`):
    1. Every entry in `frontmatter["conditions"]` on a `READY_WITH_CONDITIONS` closure artifact MUST be a YAML mapping carrying:
       - `condition`: non-empty string (for historical pre-220-F records, `description` is accepted as a legacy alias on read when `condition` is absent, while `ValidateClosureConditions` requires `condition` on new records);
       - `satisfied`: strict boolean (`true` or `false`);
       - `evidence`: non-empty string.
    2. **Open (`satisfied: false`) condition governance requirement (P6)**: whenever `satisfied` is `false` (an open condition awaiting post-closure attestation), or when strict condition linting is requested, the entry MUST also carry four non-empty governance fields:
       - `owner`: non-empty string (`operator`, `stage`, `ship`, or named actor);
       - `due_utc`: valid ISO-8601 UTC timestamp string ending in `Z` (`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z$`, per P7 UTC mandate);
       - `attestation_evidence`: non-empty string specifying the required attestation signal or artifact to close the condition;
       - `escalation_path`: non-empty string specifying the escalation route if `due_utc` expires or a successor shipment is blocked;
       - optional `backlog_item_id`: string naming the first-class backlog task created for the open condition (P2).
    3. **Historical `satisfied: true` backward compatibility**: existing committed `READY_WITH_CONDITIONS` closure records in `docs/closure/*.md` (`178-S`, `180-S`, `185-S`, `186-S`, `220-S`, `221-S`, `222-S`, `223-S`, `224-S`) carry `condition`, `satisfied: true`, and `evidence` (disclosure-only conditions already satisfied at write time). Because `satisfied` is `true`, they remain 100% valid without retroactive backfilling. For `docs/closure/170-S-162-F-post-merge-closure.md` (which has an open `satisfied: false` condition `id: "RA-2"` using legacy `description`), update its frontmatter entry to include `condition`, `owner`, `due_utc`, `attestation_evidence`, and `escalation_path` so the entire `docs/closure/*.md` corpus passes `LintClosureConditionsInDir("docs/closure")` cleanly.
    4. Wire `ValidateClosureConditions` into `evaluateClosureEvidenceCLI` (`gsd gate closure-evidence`) so a malformed condition entry (or an open `satisfied: false` condition missing `owner`, `due_utc`, `attestation_evidence`, or `escalation_path`) is surfaced deterministically with `failed_check: "condition_metadata"` (or `"frontmatter_predicate"` when evaluating completion acceptance).
* **Option B (Rejected)**: Require `owner`, `due_utc`, `attestation_evidence`, and `escalation_path` retroactively on all historical `satisfied: true` disclosure conditions in `docs/closure/*.md`. Rejected because it would force rewriting 9 historical closure records and violate the operator's backward-compatibility constraint.

### 4.2 Decision D2 — End-to-End Closure-Condition Workflow Across Ship, Orchestrator, Stage, and Operational-Closure (`FD5BE5EA` P2, `E9595107` P4, `3E1939FD` P5, `9DC3BFCF` P6)

* **Operational-Closure (`templates/skills/operational-closure/SKILL.md.tmpl` + mirror)**:
  * Document the `conditions:` frontmatter schema in Output and Step 3/3a: every condition entry carries `condition`, `satisfied` (boolean), and `evidence`, and every open (`satisfied: false`) condition (as well as every newly authored condition with a post-closure follow-up obligation) carries `owner`, `due_utc` (UTC `Z`), `attestation_evidence`, `escalation_path`, and `backlog_item_id`.
* **Ship (`templates/agents/_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md`) & P-010 Role-Boundary Carve-Out (`PRRT_kwDOVWDC_s6x1OIm`)**:
  * **Role-Boundary Alignment (`## Role Boundary (NON-NEGOTIABLE)` Backlog row in `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md`, plus `## P-010: Agent Role Boundary` in `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md`)**: Because both Ship agent files and P-010 otherwise forbid Ship from creating backlog items, add a narrowly scoped **P2 open-closure-condition tracking carve-out** (modeled directly on the existing P-021 C5 capture-only stash carve-out and P-015 INV-12 linked-deliberation archival carve-out) in both the **Allowed** and **Forbidden** columns of the `Backlog` row in `templates/agents/_ship.agent.md.tmpl:39` and `.github/agents/_ship.agent.md:48` (and in `P-010` of `workflow-policies.md(.tmpl)`): Ship remains forbidden from creating features, general tasks, subtasks, deliberations, or shipments **except** creating a P2 open-closure-condition tracking task (`backlogit_create_item` with `artifact_type: "task"`, `parent_id: {feature_id}`, `labels: "closure-condition,harness-surface:none"`, plus the two sizing update calls when `features.sizing: true`) and wiring `blocks` dependency edges (`backlogit_add_dependency`) on dependent queued successor shipments strictly during post-merge Step 5 operational closure when a shipment closes `READY_WITH_CONDITIONS` with an open (`satisfied: false`) condition. This prevents a P-010 pre-mutation self-check halt on the first open condition.
  * In Post-Merge Closure (`operational-closure` / `Stash follow-up items` step), when a `READY_WITH_CONDITIONS` closure has any open (`satisfied: false`) condition:
    1. Create one first-class backlog task per open condition (`backlogit_create_item`, `artifact_type: "task"`, `parent_id` set to the covering feature, `owner` set to the condition's `owner`, `labels: "closure-condition,harness-surface:none"`, followed by the two sizing update calls for `size` and `complexity`, with description recording `condition`, `owner`, `due_utc`, `attestation_evidence`, `escalation_path`, and the closure artifact path) and record `backlog_item_id` in the closure artifact's `conditions:` entry.
    2. Identify any queued successor shipments depending on `{shipment_id}` and wire an explicit `blocks` edge (`backlogit_add_dependency`) so DAG readiness and `pre_claim` reflect the open condition until attested.
* **Orchestrator (`templates/agents/_orchestrator.agent.md.tmpl` + `.github/agents/_orchestrator.agent.md`)**:
  * In Step 0 (`State Assessment`), add step `2c. Open closure-condition surfacing (READY_WITH_CONDITIONS)`: scan `{{DOCS_CLOSURE}}/*.md` (`docs/closure/*.md`) for `closure_status: READY_WITH_CONDITIONS` with any `satisfied: false` condition, and surface each open condition in `ORCHESTRATOR STATE` with its `shipment_id`, `owner`, `due_utc`, computed `utc_age` (and overdue flag), `backlog_item_id`, and `blocked_successors` (queued shipments blocked by `{shipment_id}`).
* **Stage (`templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md`, `3E1939FD` P5, `PRRT_kwDOVWDC_s6x1c0V`)**:
  * In Step 5 / Step 5.5 (`Shipment Assembly`), add a **Predecessor Open Closure-Condition Check** before assembling/wiring a new shipment: inspect `{{DOCS_CLOSURE}}/*.md` (`docs/closure/*.md`) for any predecessor shipment in the new shipment's `blocks` chain whose closure is `READY_WITH_CONDITIONS` with an open (`satisfied: false`) condition; surface `PREDECESSOR_OPEN_CLOSURE_CONDITION` naming the predecessor, condition, `owner`, `due_utc`, `attestation_evidence`, `escalation_path`, and `backlog_item_id`; wire an explicit `blocks` dependency from the new successor shipment onto **each unresolved open-condition `backlog_item_id`** (`backlogit_add_dependency(item_id=new_shipment_id, depends_on=backlog_item_id, dep_type="blocks")`) in addition to the predecessor shipment edge (because a `blocks` edge onto an already-shipped predecessor shipment alone is already satisfied in DAG readiness once the predecessor is archived as `shipped`, whereas the open condition's `backlog_item_id` task remains non-terminal in `queue/`); never apply `dag-root`; and record the open predecessor condition in the Stage handoff summary.

### 4.3 Decision D3 — Core Template & Dogfood Mirror Alignment (`072B7DF6`, `5C870EB2`, `FD85BC61`, `72676271`, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, `E5951CCC`, `PRRT_kwDOVWDC_s6x1c0c`)

* **Unit Isolation & Width Isolation**:
  1. **`220.001-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`)**: Implement the Go closure-condition schema validator, corpus linter, open-condition scanner, and predecessor-closure readiness evaluator (`ValidateClosureConditions`, `LintClosureConditionsInDir`, `ScanOpenClosureConditions`, `EvaluatePredecessorClosureComplete` with `TokenPredecessorClosureIncomplete = "PREDECESSOR_CLOSURE_INCOMPLETE"`) in `internal/gates/topology.go` and `internal/gates/closure_contract.go`, wire `EvaluatePredecessorClosureComplete` into `runGatePipelineTopology` (`internal/cli/cli.go:853–885` when `phase == "pre_claim"` and `shipment != ""`, with CLI regression tests in `internal/cli/cli_test.go` and gate unit tests in `internal/gates/gates_test.go` covering a successor shipment assembled *after* its predecessor shipped with an open `satisfied: false` condition and unresolved `backlog_item_id` per `PRRT_kwDOVWDC_s6x1c0V` and `PRRT_kwDOVWDC_s6x1mim`), and normalize `docs/closure/170-S-162-F-post-merge-closure.md` (`id: "RA-2"`) in the same unit (`PRRT_kwDOVWDC_s6x1mi4`) so the live-corpus `LintClosureConditionsInDir("docs/closure")` assertion passes in `220.001-T` while preserving backward compatibility for historical `satisfied: true` records in `docs/closure/*.md`.
  2. **`220.002-T` (`harness-surface:none`, `size: M`, `complexity: medium`)**: Update `templates/skills/operational-closure/SKILL.md.tmpl`, `.github/skills/operational-closure/SKILL.md`, and `.gsd/harness-manifest.yaml` (refreshing the checksum for `.github/skills/operational-closure/SKILL.md` in the same task per `PRRT_kwDOVWDC_s6x1c0c`) for P2/P6 closure-condition schema (`condition`, `satisfied`, `evidence`, `owner`, `due_utc`, `attestation_evidence`, `escalation_path`, `backlog_item_id`), `merge_commit_sha` field-name fix (`072B7DF6` Item 6), and carrying `linked_deliberation_disposition` + durable advisories (`ENGINE_SEMANTICS_UNVERIFIED`, `ENGINE_LINE_UNVERIFIED_ADVISORY`, `stranded_linked_deliberation`, `planning_error`) into the closure checklist/summary (`3B43CE5A`).
  3. **`220.003-T` (`harness-surface:none`, `size: M`, `complexity: medium`)**: Update `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, and `.gsd/harness-manifest.yaml` (refreshing the checksums for `.github/skills/shipment-reconcile/SKILL.md` and `.github/policies/workflow-policies.md` in the same task per `PRRT_kwDOVWDC_s6x1c0c`) for:
     - `file-lock` `LOCK_TOKEN=<token>` in-memory capture on acquire, `-Token <token>` / `--token <token>` on release, and non-zero ownership-refusal HALT (`184EA051`);
     - Post-Mode `HALT — restore archives` ordering (`restore -> re-run mode post -> commit only on PROCEED`) (`072B7DF6` Item 1.1, `5C870EB2` Item 3.2);
     - INV-6 engine-inertness wording alignment (`072B7DF6` Item 1.2), single `selected_close_path` <-> `pre_close.close_path_selection` mapping statement (`072B7DF6` Item 1.3), `D6` and `INV-12` first-mention anchors (`072B7DF6` Item 1.4), removal of any duplicated step-3 prose (`072B7DF6` Item 1.5), and verification that no literal `{{id}}` placeholder leaks (`072B7DF6` Item 5);
     - Scoping clarification for torn/ambiguous out-of-manifest `parent_id` descendant IDs forcing `SAFE_CLOSE` (`9D8C4949`), reconciliation of any self-contradictory "out of scope" phrasing (`AF0CC40E`), inline P-009 merge-commit reminder (`46A985E5`), P-015 INV-11 `selected` close-path alignment (`E5951CCC`), and the P-010 `Ship MUST NOT` / `Ship MAY` carve-out for P2 open-closure-condition tracking tasks (`PRRT_kwDOVWDC_s6x1OIm`).
  4. **`220.004-T` (`harness-surface:none`, `size: M`, `complexity: medium`)**: Update `templates/agents/_ship.agent.md.tmpl`, re-align `.github/agents/_ship.agent.md`, and refresh `.gsd/harness-manifest.yaml` for `.github/agents/_ship.agent.md` in the same task (`PRRT_kwDOVWDC_s6x1c0c` — so `TestManifestReportsNoDriftForActivatedSurfaces` in `internal/checkpoint/activation_test.go` passes when `build-feature` runs `go test ./...` before committing `220.004-T`) for:
     - P2 (`FD5BE5EA`, `PRRT_kwDOVWDC_s6x1OIm`) first-class backlog item creation and successor `blocks` edge wiring for open (`satisfied: false`) `READY_WITH_CONDITIONS` closure conditions, including the explicit narrow P2 open-closure-condition tracking carve-out in the `## Role Boundary (NON-NEGOTIABLE)` `Backlog` row (both `Allowed` and `Forbidden` columns) of `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md` so P-010 pre-mutation self-checks permit creating the `closure-condition` task and wiring successor `blocks` edges during post-merge closure;
     - Separation of P-014 PR merge approval from per-closure destructive `gsd shipment cascade-close` approval in Step 6.1.b / Closure Tasks, and explicit P-018 PASS requirement in Steps 7b and 14 once Copilot is engaged (`072B7DF6` Items 2 & 4, `5C870EB2` Items 1–2);
     - Full alignment of `.github/agents/_ship.agent.md` Closure Tasks (`mode: pre` -> `mode: safe-close` -> P-007 archive-integrity check -> `mode: post` with restore -> re-run `mode: post` -> commit only on `PROCEED`, `72676271`), restored PR-lifecycle and post-merge `Stash follow-up items` and `Source artifact cleanup` steps, `7c.` sub-numbering, resolved `softwaresalt/GSD` and `main`, and zero `agent-intercom` references (`FD85BC61`).
  5. **`220.005-T` (`harness-surface:none`, `size: M`, `complexity: low`)**: Update `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, and refresh `.gsd/harness-manifest.yaml` checksums for `.github/agents/_orchestrator.agent.md` and `.github/agents/_stage.agent.md`:
     - Orchestrator Step 0 open `READY_WITH_CONDITIONS` closure-condition surfacing with owner, UTC age, and blocked successors (`E9595107` P4), plus Dark Factory Mode autonomy carve-out for per-closure destructive `cascade-close` approval (`072B7DF6` Item 2.3, `5C870EB2` Item 2);
     - Stage Step 5 / Step 5.5 predecessor open closure-condition check before shipment assembly (`3E1939FD` P5, `PRRT_kwDOVWDC_s6x1c0V`), wiring `blocks` dependencies onto both the predecessor shipment and each unresolved open-condition `backlog_item_id`;
     - Refresh `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums for `.github/agents/_orchestrator.agent.md` and `.github/agents/_stage.agent.md` (`PRRT_kwDOVWDC_s6x1c0c`) and verify `gsd verify-workspace` reports 0 blockers and 0 user-modified checksum drift.

## 5. Open Questions & Risks

* **No open operator blockers**: All scope boundaries and nomenclature directives (`intercom` formerly `intercom-go`, zero `agent-intercom` re-introduction, backward compatibility for historical `satisfied: true` closure records) are explicitly settled by the operator's Batch 3 directive.
* **Requires Plan Hardening (P-006)**: `yes` — this feature spans `internal/gates/`, multiple core skill/agent/policy templates and their `.github/` mirrors, and `.gsd/harness-manifest.yaml` checksums.
