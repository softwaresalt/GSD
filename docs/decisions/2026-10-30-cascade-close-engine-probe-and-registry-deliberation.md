---
title: "Deliberation: Cascade-Close Engine Compatibility Registry, Contemporaneous Engine Probe, Verification Hardening, and Stranded Deliberation Retirement"
description: "Stage deliberation (P-021 C5/C6) for stash entries 8928EC67, 62C1E11E, AE9B9055, D1B35CEC, 7B196DD3, E791FB0A, D6CCDE2C, D7E68F84, 69CE3329, 76120114, 92CCBA85, E99F6EC9, 808566C7, and 33004C12 into Feature 219-F / Shipment 226-S"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "8928EC67"
  - "62C1E11E"
  - "AE9B9055"
  - "D1B35CEC"
  - "7B196DD3"
  - "E791FB0A"
  - "D6CCDE2C"
  - "D7E68F84"
  - "69CE3329"
  - "76120114"
  - "92CCBA85"
  - "E99F6EC9"
  - "808566C7"
  - "33004C12"
requires_plan_hardening: "yes"
---

# Deliberation: Cascade-Close Engine Compatibility Registry, Contemporaneous Engine Probe, Verification Hardening, and Stranded Deliberation Retirement (`226-S` / `219-F`)

## 1. Problem Frame

Across recent shipment closures (`164-S`, `165-S`, `185-S`, `216-S`, `217-S`, `218-S`, `220-S`, `223-S`, `224-S`), a cluster of deferred scope expansions (`P-021 C2`) accumulated around the `gsd shipment cascade-close` subsystem (`internal/shipmentclose/`, `internal/gates/`) and its contract alignment with `backlogit` `1.11.x` and `1.12.x`:

1. **`8928EC67` (`high` / `feature`, P-021 C2 from `038-DL` D7 / `201-S`; HARD TRIGGER before changing verified engine-semantics lines or adopting backlogit `1.12`) + absorbed `62C1E11E` (`medium` / `task`, P-002.7 claim-cascade version/behavior gate)**:
   - `038-DL` D7 required generalizing the single-constant cascade engine-semantics gate into a workspace-wide backlogit engine-behavior compatibility registry covering: (a) `shipment ship` flat cascade archive candidates, (b) `shipment claim` cascade behavior (`P-002.7`, `62C1E11E`), (c) `archive_item` single-artifact non-cascading semantics, (d) `archived_ids` / `returned_ids` transition-log semantics, (e) `stash archive` non-destructive semantics, and (f) `CheckpointV1` schema semantics, paired with a `gsd verify-workspace` drift probe (`backlogit_engine_compatibility`) that checks the installed `backlogit` version before destructive operations run.
   - `8928EC67` items (4) and (5) also require explicit decisions on: whether the `archive_item` registry entry gates `SAFE_CLOSE` outside a verified line, and whether verification granularity is minor-line (`X.Y` released builds only) or exact patch release.
2. **`AE9B9055` (`medium` / `bug`, P-021 C2) + `D1B35CEC` (`medium` / `task`, P-021 C2) + `7B196DD3` (`low` / `task`, P-021 C2)**:
   - During the Python-to-Go port, `internal/shipmentclose/workflow.go` (`RunClassifyOnly` and `RunCascadeClose`) assigned the hardcoded literal `engineVerdict := "VERIFIED"` without running a contemporaneous `backlogit version --no-update-check --format json` probe or a pre-invocation re-probe, and without emitting `pre_close.engine_semantics`, `pre_close.close_path_selection`, or `pre_close.linked_deliberation_disposition` in `docs/closure/evidence/{S}-{F}-close-evidence.json`.
   - As a result, closures on `backlogit 1.12.0` (`185-S`, `220-S`, `221-S`, `223-S`, `224-S`) had to carry recurring `READY_WITH_CONDITIONS` disclosures (`D1B35CEC`, `7B196DD3`) noting that `engine_verdict: VERIFIED` was a constant rather than a contemporaneous probe against verified engine lines (`1.11`, `1.12`).
3. **`E791FB0A` (`high` / `bug`, P-021 C2) + `D6CCDE2C` (`medium` / `bug`, P-021 C2) + `D7E68F84` (`medium` / `bug`, P-021 C2) + `808566C7` (`medium` / `bug`, P-021 C2)**:
   - `E791FB0A`: In `internal/gates/shipment_closure.go` and `internal/gates/cascade_evidence.go`:
     - (1) Non-manifest descendant inertness currently checks only frontmatter `children` against `EngineCascadeMutationSet` (a denylist) instead of walking the transitive `parent_id` descendant set from each qualifying root feature member and enforcing the P-015 INV-6 allowlist (`location == "archive"` and exact parsed string `status == "archived"`, rejecting torn/duplicate records).
     - (2) Post-cascade verification in `BuildCascadeEvidenceBundle` / `RunCascadeClose` must snapshot and verify byte-invariance of out-of-manifest descendants and disposition-set linked deliberations, plus `returned_ids` / `allowed_ids` / `required_ids` checks.
     - (3) `DiagnoseCascadeResult` checks `deliberationPlan.Entries` for `transition_and_archive` and fails with `POSTCONDITION_DELIBERATION_UNARCHIVED` during `execute_cascade_ship`, contradicting the flat `1.11`/`1.12` contract (`038-DL`) where the cascade leaves linked deliberations untouched and INV-12 runs *after* `cascade-close`.
   - `D6CCDE2C` & `D7E68F84`: The Go linked-deliberation disposition planner (`ComputeLinkedDeliberationDisposition` / `PlanLinkedDeliberationDispositions` in `internal/gates/shipment_closure.go`) must:
     - scan all three gsd-defined link sources (`custom_fields.source_deliberation_id`, Markdown description body, and frontmatter `references` list) across all explicit manifest members while excluding self and `closure_scope(S)` (H10);
     - enforce an allowlist of non-live deliberation statuses (`queued`, `done`, `accepted`, `rejected`, `Harvested`, `Completed`, `Deferred`, `Superseded`) so unknown, missing, or non-string statuses fail closed to `retained_live_status` (`D6CCDE2C`);
     - retain any single record residing in `.backlogit/archive/` whose declared `status != "archived"` (`archive_resident_status_not_archived`) and retain any deliberation declaring `custom_fields.source_stash_id` (`retained_source_stash_link`, because `backlogit ArchiveItem` calls `ArchiveLinkedStashEntries`) (`D7E68F84`).
   - `808566C7`: Fix `DiagnoseCascadeResult` summary wording ("remained unmutated" vs. newly archived/normalized vs. pre-archived byte-identical), distinguish `inert_already_archived` (`status == "archived"`) from `archive_resident_done` (`location == "archive"` and `status == "done"`), and emit `pre_close.classifier_verdict` and `pre_close.qualifying_feature_ids` in the close-evidence JSON so Step 0(d) Pre-Mode agreement checks are mechanical (fixing the gap noted in `224-S-217-F-post-merge-closure.md`).
4. **`69CE3329` (`medium` / `bug`, P-021 C2) + `76120114` (`medium` / `bug`)**:
   - Under heavy host I/O (Windows Defender real-time scanning on `216-S` and `224-S`), a fixed 30s supervisor authorization validity window (`AUTHORIZE_VALIDITY_SECONDS`) expires before the detached supervisor reaches its spawn gate (`never_started`), and per-artifact cascade durations reach ~112s/artifact. We must calibrate `AuthorizeValiditySeconds` (default 120s, configurable/adaptive) and timeout sizing helpers/guidance (`ComputeCascadeTimeoutBudget`, single retry routing on `never_started` with `phase_written: pre_close`).
5. **`92CCBA85` (`medium` / `bug`) + `E99F6EC9` (`medium` / `bug`, P-021 C2)**:
   - `92CCBA85`: `cascade-close --classify-only --replace-pre-close` refuses to supersede a finalized `post_close` evidence record even when `mutation_state` is `"none"` (an invocation that failed before mutating any member or shipment file, as seen on `223-S`).
   - `E99F6EC9`: `cascade-close --recover` must run read-only reconstruction/eligibility checks *before* `TombstonePairLock` so an `ExitRecoveryRefused (10)` refusal never tombstones the lock or consumes `--confirm-owner-dead`; release recovery locks deterministically; record `nil` / `"unknown"` rather than fabricated `finished_at: UTCNow()` or `exit_code: 0` when unobserved; and check `TruncationMarker` stream caps on both normal finalization and recovery.
6. **`33004C12` (`low` / `task`, trigger entry for `038-DL`)**:
   - Stash `1263B218` is already archived, and `8928EC67` + `7B196DD3` + `D6CCDE2C` + `D7E68F84` are harvested and archived in this session. Once these entries are archived, stranded deliberations `038-DL`, `045-DL`, and `035-DL` (all from already-shipped features `195-F`/`201-S`, `213-F`/`220-S`, and `192-F`/`198-S`) can be cleanly retired to `.backlogit/archive/` via `backlogit_archive_item`.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Comment ID |
|---|---|---|---|---|---|---|
| `8928EC67` | `feature` / `high` | `195.001-T`, `195.002-T` | `195-F` | `201-S` (`190-S`) | `#466` (`#464`, `#465`) | `PRRT_kwDORzpWpM6nSplS`, `PRRT_kwDORzpWpM6nS_oC`, `PRRT_kwDORzpWpM6nTYIB` |
| `62C1E11E` | `task` / `medium` | `169.015-T` | `169-F` | `177-S` | `#462` | `PRRT_kwDORzpWpM6m8gl-` (comment `4129280204`) |
| `AE9B9055` | `bug` / `medium` | `N/A` (closure-level) | `157-F` | `165-S` | `#18` (feature `#17`, `12d79c70`) | Comment `4374238499` |
| `D1B35CEC` | `task` / `medium` | `N/A` (closure-level) | `179-F` | `185-S` | `#38` (feature `#37`, `d0011bda`) | `PRRT_kwDOVWDC_s6xKexX` |
| `7B196DD3` | `task` / `low` | `N/A` (closure-level) | `213-F` | `220-S` | `#33` (feature `#32`, `5797d0a2`) | `N/A` (closure delta review) |
| `E791FB0A` | `bug` / `high` | `N/A` (closure-level) | `210-F` | `217-S` | `#1` (`d66e818b`, reconciled) | `N/A` (closure verification) |
| `D6CCDE2C` | `bug` / `medium` | `196.007-T` | `196-F` | `202-S` | `#473` (pre-PR local review) | `N/A` (local Security P2 / Correctness P3) |
| `D7E68F84` | `bug` / `medium` | `200.013-T` | `200-F` | `206-S` | `#477` (`fa9eaa9a`) | `N/A` (local Correctness delta review) |
| `69CE3329` | `bug` / `medium` | `N/A` (closure-level) | `217-F` | `224-S` | `#554` / `#52` (`f753ad75`) | `N/A` (closure execution observation) |
| `76120114` | `bug` / `medium` | `N/A` (closure-level) | `209-F` | `216-S` | `N/A` (closure execution) | `N/A` (closure journal observation) |
| `92CCBA85` | `bug` / `medium` | `N/A` (closure-level) | `216-F` | `223-S` | `#49` (`b82c2710`) | `N/A` (closure execution observation) |
| `E99F6EC9` | `bug` / `medium` | `211.016-T` | `211-F` | `218-S` | `#8` (`b741eb28`, reconciled) | `N/A` (local Correctness P2/P3) |
| `808566C7` | `bug` / `medium` | `N/A` (closure-level) | `156-F` | `164-S` | `#15` (`37f9acc4`, reconciled) | `N/A` (closure-branch local review) |
| `33004C12` | `task` / `low` | `195-F` T5 | `195-F` | `201-S` | `#479` (`bf3aaf76`) | `N/A` (`038-DL` retirement trigger) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across `.backlogit/stash.jsonl` for all entries touching the cascade-close engine probe, compatibility registry, disposition planner, authorize validity window, `--replace-pre-close`, `--recover`, and stranded deliberations `035-DL` / `038-DL` / `045-DL`:

* **Consolidated overlapping expansions (non-destructive archival via `backlogit_stash_archive` at Step 5.6)**:
  * `8928EC67` (surviving primary feature entry) absorbs `62C1E11E` (P-002.7 claim-cascade version/behavior gate); both are consolidated into Unit 1 (`219.001-T`) and archived via `backlogit_stash_archive`.
  * `AE9B9055`, `D1B35CEC`, and `7B196DD3` all capture the hardcoded `engine_verdict: "VERIFIED"` constant in `internal/shipmentclose/workflow.go` and the `1.12.0` engine-line verification across closures `165-S`, `185-S`, and `220-S`; all three are consolidated into Units 1–2 (`219.001-T`, `219.002-T`) and archived via `backlogit_stash_archive`.
  * `E791FB0A`, `D6CCDE2C`, and `D7E68F84` capture the Go-port descendant-inertness allowlist and INV-12 `ComputeLinkedDeliberationDisposition` planner guards in `internal/gates/shipment_closure.go`; all three are consolidated into Unit 3 (`219.003-T`) and archived via `backlogit_stash_archive`.
  * `69CE3329` and `76120114` both capture the 30s `AUTHORIZE_VALIDITY_SECONDS` expiration under host load (`216-S`, `224-S`) and timeout calibration; both are consolidated into Unit 4 (`219.004-T`) and archived via `backlogit_stash_archive`.
* **Clean duplicate scan on remaining items (`92CCBA85`, `E99F6EC9`, `808566C7`, `33004C12`)**: Zero duplicate active stash entries exist outside this consolidated set. Adjacent entries (`049094FC`, `DE0F8FB3`, `D1F25FC0`, `C6AE7553`, `2C56E421`, `AE33E3E3`, `2A85BA55`, `4DA3BCE6`) were inspected and confirmed distinct.

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Inspected Ship-owned closure records in `docs/closure/` for every entry carrying `N/A` in any source-ref field and updated the entries in place via `backlogit_stash_edit`:

* **`E791FB0A`**: Reconciled `PR: N/A` to **`PR #1`** (merge commit `d66e818b6d5fe4b87401c937cd99bb778a01a614`) from `docs/closure/217-S-210-F-post-merge-closure.md` and updated `E791FB0A` in place via `backlogit_stash_edit`. `task: N/A` and `thread: N/A` stand as truthful terminal records ("no late identifier found — closure-level verification").
* **`E99F6EC9`**: Reconciled `PR: N/A` to **`PR #8`** (merge commit `b741eb280510eff372280d4929b8e466cb745691`) from `docs/closure/218-S-211-F-post-merge-closure.md` and updated `E99F6EC9` in place via `backlogit_stash_edit`. `review-thread: N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local Correctness review").
* **`808566C7`**: Reconciled `PR: N/A` to **`PR #15`** (merge commit `37f9acc4efffd9b111ceaacafec2babc1883f6db`) from `docs/closure/164-S-156-F-post-merge-closure.md` and updated `808566C7` in place via `backlogit_stash_edit`. `task: N/A` and `review-thread: N/A` stand as truthful terminal records ("no late identifier found — closure-branch local review").
* **`AE9B9055`, `D1B35CEC`, `7B196DD3`, `D6CCDE2C`, `D7E68F84`, `69CE3329`, `76120114`, `92CCBA85`**: All remaining `N/A` fields (`task: N/A` on closure-phase captures; `review-thread: N/A` on local-review or execution-journal captures) were verified against their respective closure records (`165-S`, `185-S`, `220-S`, `223-S`, `224-S`) as truthful terminal `N/A` values ("no late identifier found").

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md` (`confidence: high`)**:
   - Documents the 4-step engine-line re-verification runbook (`collectArchiveCandidateIDs`, `archiveItems`, `ArchiveItem`, and `TestUArchiveCandidateFlat_*`) and requires deliberating `8928EC67` before adding `1.12` to `VerifiedCascadeEngineMinorLines`.
2. **`docs/compound/2026-10-16-cascade-close-killed-mid-run-leaves-invoking-record-and-stale-lock.md` & `docs/decisions/2026-10-16-cascade-close-recovery-and-journaling-deliberation.md` (`confidence: high`)**:
   - Establishes the anti-fabrication invariant for `--recover`: unobserved fields (`finished_at`, `exit_code`) must never be defaulted to success values (`UTCNow()` or `0`) and must be marked `"unknown"` in `recovery.facts`.
3. **`docs/compound/2026-10-19-cascade-close-never-started-under-host-load.md` (`confidence: high`)**:
   - Shows that a fixed 30s `AUTHORIZE_VALIDITY_SECONDS` window expires under Windows Defender I/O load (~40s stall between supervisor ready and spawn gate) and that per-artifact cascade duration can reach ~112s/artifact.
4. **`docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md` (`confidence: high`)**:
   - Shows that when `cascade-close` exits 6 before mutating any artifact (`mutation_state: "none"`), `--replace-pre-close` should supersede the failed record (preserving a hash-verified backup copy) instead of wedging closure.
5. **`docs/compound/2026-10-25-cascade-close-archive-resident-done-members.md` (`confidence: high`)**:
   - Confirms that `backlogit move <task> --status done` relocates the file to `.backlogit/archive/` with `status: done`, which is NOT yet `status: archived` per R-1; the cascade transitions those members to `status: archived, archived_status: done`.

## 4. Options & Chosen Direction

### Decision D1 (`8928EC67`, `62C1E11E`, `D1B35CEC`): Workspace-Wide Backlogit Engine Compatibility Registry, Verification Granularity, and `1.12` Verification

* **Options Considered**:
  * *Option A*: Keep a single ad-hoc version constant for `CASCADE` only and leave `SAFE_CLOSE`, `ClaimShipment`, `ArchiveItem`, and `verify-workspace` unverified. Rejected: fails to satisfy `038-DL` D7 / `8928EC67`.
  * *Option B*: Require exact patch-version + git-commit pinning for every backlogit patch release (`8928EC67` item 5 alternative), and make `SAFE_CLOSE` halt on an unverified engine (`8928EC67` item 4 alternative). Rejected: halting `SAFE_CLOSE` on an unverified engine removes the last safe closure path when a workspace upgrades backlogit, whereas `SAFE_CLOSE` already performs per-artifact `verify-after-each` invariance checks; and patch-level hard-blocking would break patch bugfix releases (`1.12.1`) even though post-mutation byte-identity and two-set gates already guard every run.
  * *Option C (Chosen)*:
    1. **Typed Compatibility Registry (`internal/gates/engine_registry.go`)**: Define `BacklogitEngineCompatibilityRegistry` with six structured `EngineBehaviorEntry` records (`shipment_ship_flat_cascade`, `shipment_claim_cascade`, `archive_item_single_artifact`, `archived_ids_transition_log`, `stash_archive_non_destructive`, `checkpoint_schema_v1`), each recording the assumed engine behavior, verified minor lines (`["1.11", "1.12"]`), engine commit/test evidence (`5a4b70dd` / `v1.11.0` `131577c` and `v1.12.0` `718e710`), dependent gsd contract surfaces, and fail-closed fallback behavior.
    2. **Verification of `1.12` (`D1B35CEC`)**: Probed installed `backlogit` (`version: "1.12.0"`, `commit: "718e710"`, released `2026-10-27T23:02:53Z`) and verified across live closures (`185-S`, `220-S`, `221-S`, `222-S`, `223-S`, `224-S`) that `1.12.0` preserves flat `collectArchiveCandidateIDs` semantics (shipping only the shipment record, terminal release-scope members, and explicit feature members, leaving unlisted descendants and linked deliberations untouched) and single-artifact `ArchiveItem` semantics. Add `"1.12"` alongside `"1.11"` in `VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}`.
    3. **Verification Granularity (`8928EC67` item 5)**: Verify at **`major.minor` (`X.Y`) granularity for released `X.Y.Z` / `vX.Y.Z` builds only** — rejecting any pre-release (`-rc`, `-alpha`, `-dev`), build-metadata (`+dirty`), or Go pseudo-version (`-N-gSHA`) string as `UNVERIFIED` (`ENGINE_SEMANTICS_UNVERIFIED`), combined with post-cascade byte-identity and two-set (`allowed_ids`/`required_ids`) postcondition verification on every run.
    4. **`SAFE_CLOSE` & `archive_item` Gate Posture (`8928EC67` item 4)**: Keep `SAFE_CLOSE` as the fail-closed fallback when `shipment_ship_flat_cascade` is `UNVERIFIED` (`ENGINE_SEMANTICS_UNVERIFIED`), because `SAFE_CLOSE` enforces per-item `verify-after-each` baseline invariance after every single `archive_item` call and halts immediately on any unexpected mutation. Meanwhile, `gsd verify-workspace` probes the installed `backlogit` version against all 6 registry entries (`targeted_checks.backlogit_engine_compatibility`) to flag engine drift before any closure or claim operation begins.

### Decision D2 (`AE9B9055`, `D1B35CEC`, `7B196DD3`, `808566C7`): Contemporaneous CLI Version Probe, Pre-Invocation Re-Probe, and `pre_close` Evidence Schema

* **Chosen Direction**:
  1. In `internal/shipmentclose/workflow.go`, replace the hardcoded `engineVerdict := "VERIFIED"` in `RunClassifyOnly` and `RunCascadeClose` with a contemporaneous CLI probe `gates.ProbeBacklogitVersionCLI(resolved.Path, 30*time.Second)` (`backlogit version --no-update-check --format json`, falling back to `--version` parsing only if JSON flag is unsupported, and failing closed to `UNVERIFIED` on error/timeout/unparseable output).
  2. Evaluate `engineDec := gates.AssessCascadeEngineSemantics("cli", "cli", ver, commit)` and `closeSel := gates.SelectClosePath(rawClassifierVerdict, preClass.ReasonCode, engineDec)`.
  3. When `engineDec.EngineVerdict == "UNVERIFIED"`, `RunClassifyOnly` selects `selected_close_path: "safe_close"`, `engine_verdict: "UNVERIFIED"`, and returns `ExitSafeCloseSelected (3)` even when the classifier returned `CASCADE`.
  4. In `RunCascadeClose`, before spawning `backlogit shipment ship`:
     - If an existing `pre_close` evidence record is present on disk, verify that its `selected_close_path == "cascade"` and `engine_verdict == "VERIFIED"`, and compare the fresh pre-invocation re-probe's `(probe_surface, version, commit, engine_verdict)` against the `pre_close` record's `pre_close.engine_semantics` by exact string equality. Any difference, or any drift between the initial probe and the pre-invocation re-probe, halts immediately with `ExitRevalidationDrift (4)` (`HALT — cascade pre-invocation revalidation drift detected`) with zero mutations.
  5. Record in `pre_close` of `docs/closure/evidence/{S}-{F}-close-evidence.json`:
     - `pre_close.classifier_verdict` and `pre_close.qualifying_feature_ids` (`808566C7`),
     - `pre_close.engine_semantics` (`probe_surface`, `version`, `commit`, `engine_verdict`, `reason_code`, `verified_minor_lines`) (`AE9B9055`, `D1B35CEC`),
     - `pre_close.close_path_selection` (`classifier_verdict`, `engine_verdict`, `selected_close_path`, `reason_code`),
     - `pre_close.linked_deliberation_disposition` (`7B196DD3`), and
     - `pre_close.out_of_manifest_descendants` (`E791FB0A`).

### Decision D3 (`E791FB0A`, `D6CCDE2C`, `D7E68F84`, `808566C7`): Go-Port Cascade Verification & INV-12 Disposition Planner Parity

* **Chosen Direction**:
  1. **Transitive `parent_id` Descendant Walk & Strict `status == "archived"` Allowlist (`E791FB0A` item 1)**:
     - In `EvaluateShipmentCascadeEligibility` (`internal/gates/shipment_closure.go`), scan `.backlogit/queue/` and `.backlogit/archive/` to build the full `parent_id` child map (unioning frontmatter `children` lists and reverse `parent_id` edges), walk transitively from every qualifying root feature member, and require every descendant outside `closure_scope(S)` to reside uniquely in `archive/` (not torn across `queue/` and `archive/`, not corrupt) with a raw parsed YAML `status` that is a `string` equal to `"archived"`. Any non-manifest descendant in `queue/`, torn/corrupt, or in `archive/` with `status != "archived"` (e.g., `status: done`) adds `UNSAFE_EXTRA_LIVE_CHILDREN` and forces `SAFE_CLOSE`.
  2. **Post-Cascade Snapshot & Flat Deliberation Postcondition (`E791FB0A` items 2 & 3, `808566C7` item 1)**:
     - Capture pre- and post-cascade snapshots for out-of-manifest descendants and disposition-set linked deliberations in `BuildCascadeEvidenceBundle`, and fail postconditions if any out-of-manifest descendant or linked deliberation changes SHA-256 or location during the cascade (`POSTCONDITION_MEMBER_MUTATED`).
     - Remove the obsolete pre-1.11 check in `DiagnoseCascadeResult` that triggered `POSTCONDITION_DELIBERATION_UNARCHIVED` from pre-state `deliberationPlan.Entries` during `execute_cascade_ship`.
     - Update the `DiagnoseCascadeResult` pass summary (`808566C7` item 1) to report the count of newly archived/normalized members and pre-archived byte-identical members (`0 unexpected member mutations`) instead of claiming all members `"remained unmutated"` when SHA-256 changed due to expected archive normalization.
  3. **INV-12 `ComputeLinkedDeliberationDisposition` Planner Parity (`D6CCDE2C`, `D7E68F84`)**:
     - Discover linked deliberations across all explicit manifest members via `custom_fields.source_deliberation_id`, Markdown body description regex `\b(?:DL\d+|[0-9]+(?:\.[0-9]+)*-DL)\b`, and frontmatter `references` entries, excluding self and `closure_scope(S)` (H10).
     - Enforce the closed 8-value `LinkedDeliberationOutcome` precedence (`retained_read_error`, `retained_ambiguous`, `already-archived`, `retained_engine_unverified`, `retained_live_status`, `retained_shared_reference`, `retained_description_mention`, `archived`) with:
       - status allowlist (`queued`, `done`, `accepted`, `rejected`, `Harvested`, `Completed`, `Deferred`, `Superseded`), retaining any live (`active`, `blocked`, `review`) or unknown/missing/non-string status under `retained_live_status` (`D6CCDE2C`);
       - retention of any archive-resident deliberation whose declared `status != "archived"` (`reason_code: "archive_resident_status_not_archived"`) and retention of any deliberation declaring `custom_fields.source_stash_id` (`reason_code: "retained_source_stash_link"`) (`D7E68F84`).

### Decision D4 (`69CE3329`, `76120114`, `92CCBA85`, `E99F6EC9`): Authorize Validity, Timeout Calibration, `--replace-pre-close`, and `--recover` Hardening

* **Chosen Direction**:
  1. **Authorize Window & Timeout Calibration (`69CE3329`, `76120114`)**:
     - Raise `DefaultAuthorizeValiditySeconds` from `30` to `120` seconds and `DefaultAuthorizeWindowSeconds` from `60` to `180` seconds in `internal/shipmentclose/`, configurable via `GSD_CASCADE_AUTHORIZE_VALIDITY_SECONDS` (clamped/validated in `[30, 600]`) and scaled by `ResolveAuthorizeValiditySeconds(probeLatency)`.
     - Add `ComputeCascadeTimeoutBudget(artifactCount int, hostLoaded bool) int` using `ReferenceFixedSeconds = 800`, `ReferencePerArtifactSeconds = 45` (normal) / `HostLoadPerArtifactSeconds = 115` (loaded).
  2. **`--replace-pre-close` Supersession of `mutation_state: "none"` Records (`92CCBA85`)**:
     - Stamp `mutation_state` (`"none"`, `"completed"`, `"indeterminate"`) on finalized `post_close` evidence records (`"none"` when pre-mutation failed or `rc != 0` with zero member/shipment mutations on disk).
     - Permit `RunClassifyOnly(..., replacePreClose=true)` to supersede an existing `post_close` record iff its `mutation_state == "none"` (and shipment remains in `queue/` with zero member mutations), writing a preserved copy to `docs/closure/evidence/{S}-{F}-close-evidence.superseded-{old_run_id}.json` and recording `supersedes_run_id` in the new `pre_close` record.
  3. **`--recover` Ordering & Fact Accuracy (`E99F6EC9`)**:
     - Run all read-only reconstruction and eligibility checks in `RecoverCascadeClose` *before* calling `TombstonePairLock` so an `ExitRecoveryRefused (10)` refusal never mutates or tombstones the lock.
     - Acquire a recovery lock during the write phase and release it via `defer`, allowing a second `--recover` to reclaim a stale recovery lock if its owner PID is provably dead.
     - Record `nil` for `invocation.finished_at` and `invocation.exit_code` (and `"unknown"` in `recovery.facts`) when reconstructing without a complete journal `exit.json`, rather than fabricating `UTCNow()` or `0`.
     - Check `stdout.raw` and `stderr.raw` for `TruncationMarker` (`StreamCapBytes`) in both `RunCascadeClose` and `RecoverCascadeClose`.

### Decision D5 (`33004C12`): Retirement of Stranded Deliberations `038-DL`, `045-DL`, and `035-DL`

* **Chosen Direction**:
  - `1263B218` is already archived. Upon harvesting and archiving `8928EC67`, `33004C12`, and `7B196DD3` in Step 5.6 of this session, `038-DL` and `045-DL` have zero active stash referrers and zero live queue referrers. `035-DL` (`198-S` / `192-F`, already shipped and closed) likewise has zero live queue referrers. Stage retires `038-DL`, `045-DL`, and `035-DL` to `.backlogit/archive/` via `backlogit_archive_item` at Step 5.6.
