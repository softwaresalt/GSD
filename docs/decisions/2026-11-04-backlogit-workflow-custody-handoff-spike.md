---
title: "Spike: Backlogit 1.13.0 Workflow Custody Contract and GSD Pre-Claim Baseline / Stage Ownership Seams"
source: docs/decisions/2026-11-04-backlogit-workflow-custody-handoff-spike.md
doc_type: decision
description: "Hands-on investigation of local backlogit 1.13.0 (5d47e8d) custody preview/offer/accept/verify contracts, branch-scope constraints, and GSD pipeline-topology pre_claim baseline capture seams for stash 1D48B514."
docline:
  type: spike
  date: 2026-11-04
  time_box: "2h"
  conclusion: proceed
  confidence: high
  linked_parent_work_item: null
  promoted_to: ["plan"]
  tags: [custody, worktree-baseline, pre-claim, pipeline-topology, stage-handoff, windows]
observed_revision: "46bf4157b1001090efa6cd9b4f09e6d2eff35fb4"
observed_at: "2026-11-04T02:32:00Z"
stash_entries:
  - "1D48B514"
---

# Spike: Backlogit 1.13.0 Workflow Custody Contract and GSD Pre-Claim Baseline / Stage Ownership Seams

## 1. Scope & Investigation Goal

### 1.1 Goal Question

How does the local `.\.bin\backlogit.exe` `1.13.0` (`commit 5d47e8d`, build `2026-11-03T18:02:00Z`) `custody` command family (`preview`, `offer`, `accept`, `verify`) validate, persist, and verify workflow custody handoffs, and how must it be integrated with GSD's `gsd gate pipeline-topology --phase pre_claim`, `CaptureWorktreeBaselineForShipment`, and `WorktreeCleanlinessCheck` so that:

1. Orchestrator advisory `pre_claim` eligibility probes do not freeze freshly Stage-authored publication artifacts (`docs/decisions/`, `docs/plans/`, `docs/reviews/`, `docs/memory/`) as `foreign_paths` in `.gsd/worktree-baseline.json`;
2. Legitimate Stage outputs (including subsequent Stage revisions and new `docs/reviews/review-history/*-attempt-NN.md` files) can be published by Orchestrator Step 1.5 and carried into Ship claim without triggering `FOREIGN_FILE_OVERLAP` or `WORKTREE_DIRTY`;
3. Genuinely pre-existing human/operator/other-agent work stays excluded in `foreign_excluded_paths` and still blocks with `FOREIGN_FILE_OVERLAP` if touched or claimed;
4. Arbitrary caller ownership claims (such as passing `--owned-path` on foreign or unreferenced files, or offering `agent_workflow_handoff` on non-Stage paths) are rejected fail-closed; and
5. Stage session memory cross-reference defects (such as citing a non-existent review-history filename) are caught rather than silently published?

### 1.2 Success Criteria & Scope Constraints

* **Success Criteria**:
  * Verify the exact CLI flags, JSON-RPC envelopes, receipt/entry schemas, enum sets, path-scope rules, authority profiles, and branch constraints of `.\.bin\backlogit.exe custody {preview,offer,accept,verify}` using read-only and `--dry-run` probes only.
  * Trace the exact code paths in `internal/cli/cli.go` (`runGatePipelineTopology`, lines `1038–1068`) and `internal/gates/worktree.go` (`WorktreeCleanlinessCheck`, `CaptureWorktreeBaselineForShipment`, `FilesystemTopologyReaders.WorktreeBaseline`, `ShipmentOwnedPaths`).
  * Formulate an actionable, high-confidence recommendation that feeds directly into `deliberate` and `impl-plan`.
* **Scope Constraints**:
  * Strictly read-only / `--dry-run` exploration inside `C:\Source\GitHub\GSD` on branch `plan/backlogit-workflow-custody-handoff`.
  * No mutation of `.gsd/worktree-baseline.json`, no live `custody offer` or `custody accept` writes, no branch switching, and no inspection of sibling repositories outside CWD.

## 2. Prior Work & Learnings Consulted

1. **`docs/decisions/2026-10-30-dark-factory-autonomy-and-clean-tree-deliberation.md` & `.backlogit/archive/222.001-T.md` (`229-S` / `222-F`)**:
   * Introduced the Two-Part Clean-Tree Contract: Part A always-allowed files (`.gitignore`, `.gsd/config.yaml`, `<backlog_dir>/stash.jsonl`) and Part B dynamic foreign-delta baseline (`.gsd/worktree-baseline.json`).
   * Wired `runGatePipelineTopology` (`internal/cli/cli.go:1040-1052`) to set `capture = true` automatically on any passing `pre_claim` invocation, even without `--capture-baseline`.
2. **`docs/compound/2026-10-10-operator-staged-config-carry-forward-and-route-pin-cascade.md`**:
   * Documents `worktree_cleanliness` carry-forward rules and LF vs. CRLF digest handling on Windows.
3. **`docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`**:
   * Documents Windows symlink, directory junction (`isReparsePoint`), and 8.3 short-name containment checks (`pathNoLinks`).
4. **`docs/compound/2026-10-28-review-authority-admission-pitfalls.md`**:
   * Documents `internal/ops` review-manifest normalization (`ReadReviewManifest`, `NormalizeReviewManifest`) and binding review attempts to `plan_id` / `plan_path`.

## 3. Codebase & Binary Investigation Findings

### 3.1 Root Cause Trace in GSD (`internal/cli/cli.go` & `internal/gates/worktree.go`)

1. **Unconditional Baseline Write During "Read-Only" Advisory `pre_claim` (`internal/cli/cli.go:1040-1052`)**:
   * In `runGatePipelineTopology`:
     ```go
     capture := captureBaseline
     if !capture && len(blocking) == 0 && !claimNotObserved {
         switch phase {
         case "pre_claim":
             capture = true
         case "post_claim":
             if b, _, berr := readers.WorktreeBaseline(); berr == nil && b == nil {
                 capture = true
             }
         }
     }
     if capture {
         _, captureErr = gates.CaptureWorktreeBaselineForShipment(workspace, readers.BacklogPrefix, shipment)
     }
     wc := gates.WorktreeCleanlinessCheck(workspace, readers)
     ```
   * Although `.github/agents/_orchestrator.agent.md` Step 0.2b and P-017 Activation Preflight describe `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` as a **read-only advisory probe** ("no backlog, worktree, branch, or grant mutation"), `internal/cli/cli.go` unconditionally sets `capture = true` whenever earlier checks (`branch_ownership`, `active_shipment_invariant`, `worktree_topology`, `hold_eligibility`, `backlog_state`, `shipment_readiness`) do not block.
   * Because `CaptureWorktreeBaselineForShipment` runs **before** `WorktreeCleanlinessCheck`, any dirty non-Part-A, non-backlog, non-stash-referenced file in the working tree is written into `.gsd/worktree-baseline.json` under `foreign_paths` and then immediately read back by `WorktreeCleanlinessCheck` on the next line as `foreign_excluded_paths`, causing `pre_claim` to return `PASS` (`CARRY_FORWARD_ELIGIBLE` or `WORKTREE_CLEAN`) while silently freezing those files as foreign!
2. **Stage-Authored Publication Artifacts Are Misclassified as Foreign (`internal/gates/worktree.go:724-770`)**:
   * `CaptureWorktreeBaselineForShipment` only excludes `worktreeDeltaAllowed` (Part A files, `.gsd/worktree-baseline.json`, `.gsd/gates/`, `.gsd/carry-forward.yaml`, and `<backlog_dir>/`) and `stashQualified` (`StashReferencedPaths`, which only matches new `docs/*.md` files named in an **active** stash entry).
   * When Stage finishes staging a shipment (Steps 1–5.6), it creates `docs/decisions/*.md`, `docs/plans/*.md`, `docs/reviews/*.md`, `docs/reviews/review-history/*.md`, and `docs/memory/YYYY-MM-DD/*.md`, links them in `.backlogit/queue/<shipment_id>.md` and member items, and archives the consumed stash entries in Step 5.6.
   * Consequently, on `2026-11-01T18:27:48Z`, when Orchestrator probed `233-S`, `CaptureWorktreeBaselineForShipment` froze all 9 Stage-authored documentation artifacts for `233-S` and `234-S` into `.gsd/worktree-baseline.json` as `foreign_paths`.
   * When Stage subsequently refactored 7 of those 9 files (`6B23AD1F` at `20:28Z` and `A3`/`B2` at `23:58Z`) and added `attempt-02`/`attempt-03` review-history files, re-running `pre_claim` at `2026-11-02T00:06:26Z` blocked on `SHIPMENT_ON_HOLD` (`len(blocking) > 0`, so `capture` was `false`) and `WorktreeCleanlinessCheck` compared the refactored files against the `18:27:48Z` baseline:
     * The 7 refactored Stage files failed `foreignDigestMutated(workspace, path, be)` -> `FOREIGN_FILE_OVERLAP`;
     * The new review-history `attempt-02` file was outside both `carry_forward_paths` and `foreign_paths` -> `blocking_paths`!

### 3.2 Verified `.\.bin\backlogit.exe` `1.13.0` (`5d47e8d`) Custody Contract

Through read-only `custody --help`, `custody preview`, `custody verify`, `custody offer --dry-run`, and binary symbol/rodata inspection of `.\.bin\backlogit.exe` (`1.13.0`, commit `5d47e8d`), we verified the complete upstream contract:

1. **Subcommands & Flags**:
   * `backlogit custody preview <shipment-id> [--branch <branch>] --candidates <json-array> [--json]` (read-only; works without SQLite cache; mirrors `backlogit_custody_preview`).
   * `backlogit custody offer <shipment-id> --spec <receipt-json> [--dry-run] [--json]` (writes handoff offer to shipment frontmatter `custom_fields.workflow_custody`, shipment item log, and SQLite `custody_receipts`; degrades with `db: "unavailable"` when SQLite cache cannot open; `--dry-run` validates without writing; mirrors `backlogit_custody_offer`).
   * `backlogit custody accept <shipment-id> --receipt-id <id> --by <role> [--auth-token <token>] [--idempotency-key <key>] [--nonce-store-path <path>] [--operator-pins-file <path>] [--dry-run] [--json]` (accepts an offered receipt; mirrors `backlogit_custody_accept`).
   * `backlogit custody verify <shipment-id> [--branch <branch>] [--nonce-store-path <path>] [--operator-pins-file <path>] [--json]` (read-only verification of recorded custody receipts against live Git state; mirrors `backlogit_custody_verify`).
2. **Envelope & Receipt Schema (`workflow-custody/v1`)**:
   * Stored in shipment frontmatter `custom_fields.workflow_custody` (`schema_version: "workflow-custody/v1"`, `workflow_id`, `shipment_id`, `scope_branch`, `base_commit_sha`, `custody_revision`, `active_receipt_id`, `receipts`).
   * Direct mutation via `backlogit update` is blocked by `guardWorkflowCustodyMutation` (`custody: workflow_custody may change only through governed custody operations`).
   * Validated receipt fields (`validateCustodyReceipt` / `custodyValidateOfferSpec`):
     * `receipt_id`: non-empty string
     * `revision`: integer `>= 1` (must equal `custody_revision + 1` on `offer`)
     * `kind`: `"stage_to_ship_handoff"` | `"preexisting_adoption"` | `"ship_task_custody"`
     * `authority_profile`: `"agent_workflow_handoff"` | `"operator_verified"`
     * `status`: `"offered"` | `"accepted"` | `"superseded"` | `"rejected"` | `"expired"` (must be `"offered"` on `offer`)
     * `producer_role` / `accepting_role` / `allowed_action`:
       * For `stage_to_ship_handoff`: `producer_role: "stage"`, `accepting_role: "ship"`, `allowed_action: "stage_artifact_commit"`
       * For `preexisting_adoption`: `producer_role: "operator"`, `accepting_role: "ship"`, `allowed_action: "preexisting_adoption_commit"`
     * `candidate_set_digest`: SHA-256 hex digest over `workflow-custody/candidate-set/v1`
     * `entries`: non-empty list of entries with `path`, `change_kind` (`added` | `modified` | `deleted` | `renamed`), `staged_state` (`unstaged_only` | `staged_only` | `staged_matches_worktree` | `staged_diverges_accepted`), `contributor` (`stage` | `operator` | `ship`), `source_kind` (`stage_artifact` | `operator_code_or_doc`), `base_blob_sha256`, `index_sha256`, `worktree_sha256`, `patch_digest_sha256` (`workflow-custody/patch/v1`).
3. **Strict Path Scope & Authority Escalation (`custodyPathInHandoffScope` & `custodyRequiredProfileFor`)**:
   * `custodyPathInHandoffScope` (verified at `.data` slice `0x14140fbb0` in `.\.bin\backlogit.exe`) admits `agent_workflow_handoff` **only** for paths under:
     * `<storage_root>/queue/` (e.g., `.backlogit/queue/`)
     * `<storage_root>/archive/` (e.g., `.backlogit/archive/`)
     * `docs/decisions/`
     * `docs/plans/`
     * `docs/exec-plans/`
     * `docs/reviews/`
     * `docs/memory/`
   * Live probe confirmation:
     * Passing `docs/plans/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan.md`, `docs/decisions/...`, `docs/reviews/...`, `docs/reviews/review-history/...`, and `docs/memory/2026-11-01/...` to `custody preview 233-S` with `contributor: "stage"`, `source_kind: "stage_artifact"` returned `required_authority_profile: "agent_workflow_handoff"`, and `custody offer 233-S --spec ... --dry-run` returned exit `0` (`status: "offered"`).
     * Passing `start.ps1` with `contributor: "stage"`, `source_kind: "stage_artifact"` to `custody preview 233-S` automatically escalated `required_authority_profile` to `"operator_verified"`, and `custody offer --dry-run` with `authority_profile: "agent_workflow_handoff"` rejected it with `entries require operator_verified`.
   * `operator_verified` requires `--auth-token` signed by an Ed25519 key pinned in `--operator-pins-file` (must resolve **outside** the workspace root) and a one-time nonce in `--nonce-store-path` (must also resolve **outside** the workspace root).
4. **Critical Branch-Scope Finding (`custodyRefuseDefaultBranch`)**:
   * `custodyPreviewBranch`, `custodyMutationContext` (used by `custody offer` and `custody accept`), and `ValidateCustodyEnvelope` call `custodyRefuseDefaultBranch`, which rejects `main`, `master`, `develop`, `trunk`, and `refs/remotes/origin/HEAD` with `custody_default_branch_forbidden: custody: default branch cannot be a custody scope: "main"`.
   * Furthermore, `custodyEnvelopeForOffer`, `custodyAccept`, and `VerifyCustodyState` bind `envelope.ScopeBranch` to the checked-out non-default branch and emit `WRONG_BRANCH` if evaluated on a different branch.
   * **Implication for GSD**: While `backlogit custody` provides cryptographic receipt handoffs on non-default branches (`plan/*`, `chore/stage-*`, `feat/*`, `chore/*`), GSD's `pipeline-topology` gate also runs from the **default-branch vantage (`main`)** during Orchestrator Step 0.2b, P-017 Activation Preflight, and Ship's pre-branch `pre_claim` check, and across branch transitions (`chore/stage-{id}` -> `main` -> `feat/{slug}`). Therefore, GSD's `internal/gates/worktree.go` must support **both** (a) `workflow-custody/v1` receipt verification AND (b) deterministic backlog + review-manifest + Stage-memory provenance verification (`StageCustodyPaths`), coupled with non-mutating advisory `pre_claim` probing (`--advisory`).

## 4. Recommendation & Confidence

> **Supersession Notice (2026-11-05 / Updated 2026-11-07 — Superseded in Part by Deliberation `D1`–`D6`, Spike Probe `docs/decisions/2026-11-05-backlogit-custody-receipt-lifecycle-probe.md`, and Active Implementation Plan Revision 26)**:
> The historical spike recommendation below is preserved verbatim as the original investigation record at `2026-11-04T02:32:00Z` (`observed_revision: 46bf4157b1001090efa6cd9b4f09e6d2eff35fb4`), **not** as current implementation authorization where refined by subsequent deliberation, empirical provider receipt-lifecycle and synthetic `C6` commit probing, and review:
> 1. **No Auto-Pruning or Unauthenticated Release of Existing `baseline.ForeignPaths` (`P1-1` Anti-Laundering Rule, Informational vs. Blocking Diagnostics, & Path-Scoped Operator Disposition)**: The clause in item 1 below recommending *"pruning any newly Stage-proven paths"* from an already-captured `baseline.ForeignPaths` is **SUPERSEDED** by `docs/decisions/2026-11-04-backlogit-workflow-custody-handoff-deliberation.md` (`D2`) and `docs/plans/2026-11-04-backlogit-workflow-custody-handoff-plan.md` (Revision 26, Unit 1 / `228.001-T`). Under the active contract, `StageCustodyPaths` are excluded when `CaptureWorktreeBaselineForShipment` creates an initial baseline, and `TransitionWorktreeBaselineForShipment` prevents subsequent non-advisory `pre_claim` runs from re-snapshotting new Stage edits into `ForeignPaths`, but **any path already recorded in `baseline.ForeignPaths` is NEVER automatically pruned, converted, or released via later Chain B references, `stash.jsonl` mentions, or any unsigned/backdated `stage_to_ship_handoff` (`agent_workflow_handoff`) receipt**. Ordinary unchanged unrelated foreign entries in `baseline.ForeignPaths` stay in `details.foreign_excluded_paths` (emitting only informational `details.stage_custody_info`, never blocking publication), whereas if a protected `baseline.ForeignPaths` entry is mutated, lacks `IndexMode`, or is claimed/referenced by the in-scope shipment batch's Chain A receipt, Chain B rooted DAG, or active `stash.jsonl`, it emits blocking `baseline_foreign_path_retained: <path>` in `details.stage_custody_warning` and blocks fail-closed. Programmatic release of a protected `baseline.ForeignPaths` entry is restricted solely to a path-scoped, Ed25519-signed `operator_verified` (`preexisting_adoption`) receipt (preserving all other `baseline.ForeignPaths` entries, modes, and hashes untouched) or an explicit human-operator baseline re-capture after verifying all non-Stage foreign entries.
> 2. **Pinned Local CLI `--help` / `metadata catalog` Contract, Harness Template `--dry-run={{dry_run}}` Mapping on Both `custody_offer` and `custody_accept`, & Provider-Verified Staging Order Supporting Proposed GSD Integration (`docs/decisions/2026-11-05-backlogit-custody-receipt-lifecycle-probe.md`)**: All normative `backlogit 1.13.0` (`5d47e8d`) custody CLI/MCP/payload contracts in Active Plan Revision 26 are verified strictly from pinned local `.\.bin\backlogit.exe` `--help`, `metadata catalog`, and empirical provider CLI probes in `.proof-scratch/custody-receipt-probe-20261105a` (`backlogit custody preview {{shipment_id}} --candidates {{candidates}}`, `backlogit custody offer {{shipment_id}} --spec {{spec}} --dry-run={{dry_run}}`, `backlogit custody accept {{shipment_id}} --receipt-id {{receipt_id}} --by {{by}} --dry-run={{dry_run}}` [where both harness templates always render `--dry-run={{dry_run}}` because GSD has no runtime adapter that auto-appends un-templated `params` to `cli_command`, so `strconv.ParseBool` rejects omitted/unbound/non-Boolean tokens on the CLI at runtime, whereas raw CLI commands omitting `--dry-run` and direct MCP calls default omitted `dry_run` to `false` and are governed by the static agent-protocol contract, `offer-dry-run` & `C7`], and `backlogit custody verify {{shipment_id}}`, completing the 58-operation / 24-feature registry surface in `internal/verifyworkspace/backlog_registry_parity_test.go`), never from unverified upstream repository source, historical `.rodata` offset claims, or starting `backlogit mcp`. The empirical provider probe verified `backlogit 1.13.0` staging-order and dry-run acceptance eligibility only (no new GSD flags or helpers were implemented or executed during the probe), supporting the proposed GSD protocol **`Step S0 (read-only pre-offer GSD check before any git add) -> Step S1 (stage verified Stage docs) -> Step S2 (custody preview [staged_matches_worktree, with action-dependent base_blob_sha256 == '' for added vs. non-empty Git-canonical LF SHA-256 for modified, added-entry-base-digest]) -> Step S3 (Stage-only custody offer --dry-run=false) -> [Step S4a read-only pre-accept check + Step S4b live Ship custody accept --dry-run=false before Step A when a fresh Stage offer bound to selected_branch exists] -> GSD Step A -> Step B (no-op on already-staged Stage docs) -> Step C -> Step D1..D3`**.
> 3. **Four Distinct Baseline Capture/Transition Contexts with Complete 8-Check `pre_claim` Array Including `detect_before_consistency` (`PR73-1`), Shared Cross-Shipment Raw-Baseline Ownership Validation Supporting Canonical `status: archived` + `archived_status: shipped|abandoned` (`PR73-2`), Pre-Write Exclusive `os.MkdirTemp` Isolated-Index Reservation & Semantic vs. Physical Fingerprint Cleanup (`C6`, `C6-R1`, `C6-R2`), 3-Way Stage Memory Quality Across Chain A & Chain B, Captured Baseline `IndexMode`, and Per-Commit Clean-Path Baseline Transitions**: Under Active Plan Revision 26 (`D1`–`D6`, Units 1–5): (i) `rawBaseline, rawErr := LoadWorktreeBaseline(workspace)` is inspected before `readers.WorktreeBaseline()` across all 4 contexts (failing closed with `WORKTREE_STATUS_UNAVAILABLE` when `rawErr != nil`, and when `rawErr == nil && rawBaseline != nil`, evaluating `isArchivedTerminalShipmentOwner` which accepts canonical `status: archived` + `archived_status: shipped|abandoned` or direct `status: shipped|abandoned` on a unique readable `<backlog_dir>/archive/<rawBaseline.ShipmentID>.md` with `artifact_type == "shipment"` and zero live queue record while failing closed with `BASELINE_SHIPMENT_MISMATCH` on missing/non-terminal `archived_status`, wrong `artifact_type`, or malformed owner records, `PR73-2`, and Context 3 requiring all 7 preceding checks including `detect_before_consistency` in the 8-check `pre_claim` array to pass, `PR73-1`) so an accessor-masked non-terminal cross-shipment baseline (such as held `233-S`) blocks Context 1 (`--advisory`), Context 2 (`--mode manual --capture-baseline`), and Context 3 (`!advisory && len(blocking) == 0 && !claimNotObserved`) with `BASELINE_SHIPMENT_MISMATCH` (`baseline_owned_by_nonterminal_shipment`) without recommending target-shipment bootstrap or allowing manual `--capture-baseline` to overwrite `233-S`'s baseline, while `TransitionWorktreeBaselineForShipment` (Context 4) transitions only an existing baseline (`rawBaseline != nil && rawBaseline.ShipmentID == shipmentID`) and never calls `CaptureWorktreeBaselineForShipment` when `b == nil`; (ii) Step S0 runs a read-only `--advisory` check before any Stage `git add` (refusing pre-existing staged divergence `MM`/`AM`/`MD`/`AD`/unmerged/multi-record and `baseline.ForeignPaths` while allowing ordinary unstaged ` M` edits and untracked `??` files); (iii) Step D1–D3 refuses pre-existing `.gsd/gates/publication-<id>.index` or `.index.lock` files before `read-tree`, reserves a private current-run-exclusive directory via `os.MkdirTemp(filepath.Join(workspace, ".gsd", "gates"), "publication-"+shipmentID+"-*")`, never deletes `.index.lock`, records both `ownedIndexSemanticSHA256` (`details.publication_index_semantic_sha256`, aliased as `details.publication_index_sha256`) and pre-commit `ownedIndexRawFingerprint` (`details.publication_index_raw_sha256` + `size`/`mtime_ns`) after `update-index`, enforces both before Step D3 `git commit`, after `git commit` legitimately rewrites the `TREE` (`cache-tree`) extension refreshes `ownedIndexRawFingerprint` once to `latestVerifiedRefreshedRawFingerprint` only when created by the current run's `os.MkdirTemp` after Git exits with no lock present and `liveSemanticSHA256 == ownedIndexSemanticSHA256`, `diff-index --cached -z HEAD` empty, `HEAD~1`, `diff-tree`, and `foreign_snapshot_digest` all verified (`C6-R2`), and immediately before `os.Remove` re-reads the physical fingerprint and requires `currentPhysicalFingerprint == latestVerifiedRefreshedRawFingerprint` without another refresh on mismatch (`C6-R1`); and (iv) the 3-way Stage memory check and `ops.ReadReviewManifest` (plus `entry.BaseBlobSHA256` vs. `envelope.BaseCommitSHA`, domain-separated `entry.IndexSHA256` committed tree blob check vs. raw live `entry.WorktreeSHA256` check, and `entry.PatchDigestSHA256`) apply across both Chain A and Chain B.

* **Recommendation**: **Proceed** (`promote_to: plan`) with a cohesive 4-part integration:
  1. **Non-Mutating Advisory `pre_claim` Probe & Idempotent Baseline Capture (`internal/cli/cli.go`, `internal/gates/worktree.go`)**:
     * Add `--advisory` to `gsd gate pipeline-topology` so Orchestrator Step 0.2b and P-017 Activation Preflight never write or mutate `.gsd/worktree-baseline.json`.
     * *[Historical initial spike wording — `"pruning any newly Stage-proven paths"` superseded by Deliberation `D2` and Active Plan Revision 6 `P1-1`; see Supersession Notice above]* Even when `pre_claim` captures a baseline (without `--advisory`), exclude Stage-proven custody/provenance artifacts (`StageCustodyPaths`) from `ForeignPaths`, and when a baseline already exists for the shipment at `HEAD` (without explicit `--capture-baseline`), preserve existing foreign entries while pruning any newly Stage-proven paths instead of freezing subsequent Stage edits as foreign.
  2. **Evidence-Backed Stage Custody & Provenance Qualification (`StageCustodyPaths` in `internal/gates/worktree.go`)**:
     * Restrict candidate Stage documentation paths to regular `.md` files (`<= 1 MiB`, `pathNoLinks`, no staged divergence) under `<docsRoot>/{decisions,plans,exec-plans,reviews,memory}/`.
     * Never consult caller-supplied `--owned-path` flags when qualifying `StageCustodyPaths` or capturing `.gsd/worktree-baseline.json`.
     * Qualify a candidate path only when proven by (A) a valid `custom_fields.workflow_custody` (`workflow-custody/v1`) `stage_to_ship_handoff` receipt with matching live SHA-256 digests (or `backlogit custody verify` `HANDOFF_AGENT_VERIFIED`), OR (B) deterministic backlog & review-manifest provenance from queued shipments in `<backlog_dir>/queue/*.md` (referenced plans/decisions/reviews, `ReadReviewManifest`-validated review manifests and their `attempts` roster `docs/reviews/review-history/*.md` files, and Stage session memory files with `doc_type: memory`, `agent: stage`, matching `shipment_id`/`feature_id`, and verified existing cross-references).
  3. **Backlogit Registry & Schema Registration (`schemas/backlog-tool-registry.schema.json`, `templates/backlog/registries/backlogit.registry.yaml`, `.gsd/backlog-registry.yaml`)**:
     * Register `custody_preview`, `custody_offer`, `custody_accept`, `custody_verify` and `features.custody: true`.
  4. **Agent, Instruction, Policy & Documentation Alignment (`templates/`, `.github/`, `docs/pipeline-topology-gate.md`)**:
     * Update Orchestrator Step 0.2b, P-017 Activation Preflight, and Step 1.5 Staging Artifact Merge Gate, Stage Step 6, Ship Step 0.5, `backlogit.instructions.md(.tmpl)`, `workflow-policies.md(.tmpl)`, and `docs/pipeline-topology-gate.md`.
* **Confidence**: **High** — every contract surface was verified directly against `.\.bin\backlogit.exe` (`1.13.0`, `5d47e8d`) and the live Go gate implementation in `internal/cli/cli.go` and `internal/gates/worktree.go`.
