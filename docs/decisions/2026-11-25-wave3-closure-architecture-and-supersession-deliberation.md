---
title: "Architectural Deliberation: Wave 3 Single-Branch Draft-PR Closure (74AF1E14), Cascade Supersession Lineage (52C8BF78) & End-to-End Shaper/TOON Wiring"
description: "Mandatory P-021 C6 architectural deliberation for deferred-scope-expansion stash entries 74AF1E14 and 52C8BF78, integrating single-branch Draft-PR -> In-Branch Closure -> gh pr ready closure architecture, immutable supersedes_run_id lineage preservation, and first-class outputshape + TOON CLI/template adoption into Wave 3."
topic: "How should Wave 3 absorb deferred-scope-expansion entries 74AF1E14 (Single-Branch Draft-PR -> In-Branch Closure -> gh pr ready) and 52C8BF78 (preserve supersedes_run_id across replace-pre-close -> mutating cascade-close) alongside U3.1-U3.3 session leases, workflow composites, tokenomics, and first-class tokenizer/shaper + TOON CLI/template adoption?"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
doc_type: "decision"
source: "docs/decisions/2026-11-25-wave3-closure-architecture-and-supersession-deliberation.md"
date: "2026-11-25"
source_stash:
  - "74AF1E14"
  - "52C8BF78"
  - "947C9FD0"
  - "E547CB70"
linked_artifacts:
  - "docs/decisions/2026-11-24-stage-ship-workflow-and-reference-integration-deliberation.md"
  - "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
  - "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
  - "docs/plans/2026-11-25-wave3-session-lease-and-workflow-composites-plan.md"
  - "docs/closure/248-S-241-F-post-merge-closure.md"
  - "docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md"
tags:
  - "wave-3"
  - "single-branch-closure"
  - "draft-pr"
  - "cascade-close"
  - "supersedes-run-id"
  - "session-lease"
  - "outputshape"
  - "toon"
  - "tokenomics"
---

# Architectural Deliberation: Wave 3 Single-Branch Draft-PR Closure (`74AF1E14`), Cascade Supersession Lineage (`52C8BF78`) & End-to-End Shaper/TOON Wiring

## Problem Frame & `P-021 C5/C6` Triage Record

Wave 2 (`248-S` / `241-F`) delivered the standalone `internal/toon` SPEC v4.4 codec, `--format toon` read projections, `gsd format toon`, and `internal/outputshape` (`ShapePure`, `Shape`, `FoldSearch`, `EstimateTokens`), merging to `main` via feature PR `#120` (`a750d5d`) and post-merge closure PR `#121` (`ece3f24`). However, live execution of `248-S` exposed three concrete architectural and operational gaps that directly intersect Wave 3 (`U3.1` `internal/session`, `U3.2` `gsd workflow` + `gsd shipment close-bundle`, and `U3.3` `gsd tokenomics`):

1. **Residual Two-PR Overhead in `workflow.pr_mode: "combined"` (`74AF1E14`)**: Even with Stage + Ship unified on `feat/{capability_slug}`, post-merge closure on protected `main` still forced a separate `post-merge/{capability_slug}` branch and second PR (`#121`), plus a Windows `DETACHED_PROCESS` consoleless Git ancestry 10-second timeout inside `backlogit shipment ship` (`exit 6`). Eliminating second closure PRs completely in `combined` mode requires opening `feat/{capability_slug}` as a Draft PR (`gh pr create --draft`), running CI checks green on `last_code_affecting_head`, executing `close-bundle` + `P-020` `compact-context` + bounded Delta Re-Audit **in-place on `feat/{capability_slug}`** anchored to `last_code_affecting_head`, and promoting with `gh pr ready` for a single `--merge` (`1 Shipment == 1 Branch == 1 PR == 1 Merge`).
2. **Dropped `supersedes_run_id` Audit Lineage After `--replace-pre-close` (`52C8BF78`)**: When `RunClassifyOnly(..., replacePreClose=true)` superseded `248-S`'s no-mutation `post_close` record (`147f424d312a0ebec63afbdbe3b4b9bd`), it wrote `supersedes_run_id` onto the replacement `pre_close` record and preserved `.superseded-147f424d312a0ebec63afbdbe3b4b9bd.json` on disk, but `RunCascadeClose` (`invokingRecord`, `executeSupervisedClose`, and `safe_close` downgrade) omitted `supersedes_run_id`, severing immutable replacement lineage in the finalized `post_close` record.
3. **Unwired Wave 2 Shaper & TOON Primitives Across Runtime Surfaces**: `internal/outputshape` (`U2.3`) currently has zero callers outside `internal/outputshape/` — it is not yet exposed as a standalone CLI (`gsd shape` / `gsd tokenize`) or wired into `session` (`<= 320t` brief verification), `workflow` (`task-finish` / `pre-pr` test output shaping + `.toon` task digests), `test-graph`, `tokenomics` (`shaper_tokens_saved` + `toon_tokens_saved`), or agent/skill templates.

### Mandatory `P-021 C5/C6` Triage, Duplicate Scan & Late-Identifier Reconciliation

Both `74AF1E14` and `52C8BF78` carry the `DEFERRED SCOPE EXPANSION` precedence marker, forcing this `Step 2` `deliberate` route before Wave 3 `Step 3` planning (`P-021 C6`).

| Stash ID | Originating Source Refs (Carried Forward per `P-021 C6`) | Obligation `(A)` Unconditional Duplicate Scan (`365` Active Stash Entries) | Obligation `(B)` Late-Identifier Reconciliation Outcome |
|---|---|---|---|
| `74AF1E14` | `task: N/A`; `feature: 241-F`; `shipment: 248-S`; `PR: #120` (and citing closure `PR: #121`); `review_thread: N/A` | **`CLEAN DUPLICATE SCAN`** (`0` duplicates; `2D1C5481` verified as a distinct external-reviewer `pr_draft_only` pause gate, not single-branch closure). | Inspected `docs/closure/248-S-241-F-post-merge-closure.md`, `checkpoint-20261125-184442.json`, and all GraphQL review threads on PR `#120` (`2` `toon` threads) and PR `#121` (`5` `kbdb` shim threads): **`no late identifier found`** for `task: N/A` (shipment-level closure capture) or `review_thread: N/A` (`0` hosted threads surfaced for `74AF1E14`); `PR 120` already concrete (idempotent preservation). |
| `52C8BF78` | `task: N/A (post-merge closure)`; `feature: 241-F`; `shipment: 248-S`; `PR: #121` (reconciled from `PR N/A`); `review_thread: N/A (pre-PR local Evidence Consistency Reviewer P1)` | **`CLEAN DUPLICATE SCAN`** (`0` duplicates across all `365` active entries). | **Reconciled in place via `backlogit stash edit 52C8BF78`**: recovered **`PR #121`** (`https://github.com/softwaresalt/GSD/pull/121`, merge `ece3f24`) from Ship residual-risk records `checkpoint-20261125-184442.json` and `docs/closure/248-S-241-F-post-merge-closure.md`; **`no late identifier found`** for `task: N/A` or `review_thread: N/A` (`5/5` PR `#121` threads were `kbdb` shim findings). |
| `947C9FD0` / `E547CB70` | `947C9FD0` (`epic`, `high`, `R1`–`R6`); `E547CB70` (`PR #502`, threads `PRRT_kwDORzpWpM6pxz7M`, `PRRT_kwDORzpWpM6pyOZj`) | **`CLEAN DUPLICATE SCAN`** (`0` duplicates; previously verified in Wave 2 and re-confirmed over `365` active entries). | `0` `N/A` gaps on `E547CB70`; both `947C9FD0` and `E547CB70` remain **active** through Wave 4 closure. |

---

## Research Findings

### Codebase & Institutional Learnings Grounding

* **Topology Gate, `DOC-01` & Checkpoint Finalizer Post-Archival Blind Spots (`internal/gates/topology.go:255, 469, 1671`, `internal/detectors/doc/doc01.go:30, 122`, `internal/checkpoint/finalize.go:374`)**:
  * `EvaluatePRModeStagingAdmission` currently checks `git cat-file -e HEAD:<backlogDir>/queue/{shipment_id}.md` in both `pre_claim` and `lifecycle`, and `EvaluateActiveShipmentInvariant` requires `{shipment_id}.md` to sit in `queue/` with `status: "active"` during non-`ambient` checks. Under `74AF1E14` Phase 2, in-branch `close-bundle` moves `{shipment_id}.md` from `queue/` to `archive/` (`status: "archived"`, `archived_status: "shipped"`) **on `feat/{capability_slug}` before PR merge**. Unifying both checks onto one strict committed branch-bound proof — verifying `refs/remotes/origin/<default>^{commit}` and `merge-base`, proving `archive/{shipment_id}.md` is absent from both resolved trees via `git ls-tree`, proving `queue/{shipment_id}.md` existed in `<mergeBase>..HEAD`, and validating `HEAD` `{shipment_id}-{feature_id}-closure.md` (`isInBranch == true`) + `close-evidence.json` + `archive/{shipment_id}.md` via `ValidateClosureBundleBytes` (while modeling pending Phase 2 as a distinct non-external state) — closes every spoofing and post-archival gate blind spot across `topology.go`, `DOC-01`, and pinned-SHA `checkpoint.VerifyCheckpointTerminalCondition`.
* **Closure-Evidence Naming, Honest Pre-Merge Provenance & Post-Promotion Re-Anchoring (`internal/gates/closure_contract.go:1040, 1344` & `internal/cli/cli.go:2168`)**:
  * Checking `-post-merge-closure.md` before `-closure.md` (since `-post-merge-closure.md` is a suffix-subset of `-closure.md`) and accepting `{shipment_id}-{feature_id}-closure.md` (`closure_mode: "in_branch"`, requiring 40-hex `last_code_affecting_head` and setting `merge_commit_sha: null` in `close-evidence.json` rather than fabricating a pre-merge SHA) preserves 100% backward compatibility for `split` mode and all `61` historical `*-post-merge-closure.md` artifacts (`docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md`).
  * Per `docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md`, Phase 1 freezes `last_code_affecting_head` before Phase 2 commits closure artifacts. If Phase 3 hosted Copilot review after `gh pr ready` requires an in-scope `P-021 C1` code fix on `feat/{capability_slug}`, `close-bundle --in-branch --reanchor-in-branch --anchor-sha <descendant_40_hex>` verifies Git ancestry (`old_anchor -> new_anchor`), moves the prior `in_branch` `post_close` evidence record to `.superseded-<run_id>.json` with `supersedes_run_id`, refreshes `close-evidence.json`, and keeps the session lease open (`phase: "in_branch_closed"`, `status: "active"`) until Phase 3 readiness converges before final `gsd session release`.
* **Tier 0 Policy Alignment (`templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`)**:
  * Updating `P-015`, `P-020`, and `P-021 C5` in `workflow-policies.md` alongside `_ship` and closure skills explicitly authorizes in-branch execution on `feat/{capability_slug}` in `workflow.pr_mode: "combined"` once Phase 1 CI is green on `last_code_affecting_head`, avoiding any constitutional policy/skill contradiction.
* **Exact `52C8BF78` Producer Gap (`internal/shipmentclose/workflow.go:631, 1002, 1031, 1255` & `supervisor.go:629`)**:
  * Propagating validated 32-hex `supersedes_run_id` across every state transition (`pre_close -> pre_close`, `pre_close -> safe_close -> post_close`, `pre_close -> invoking -> post_close` attached/detached/recovered) and failing closed (`ExitLocked`) if a non-nil `supersedes_run_id` is malformed closes the lineage gap completely.
* **Windows Consoleless Git Lineage Stall (`docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md`)**:
  * Pre-writing `git commit-graph write --reachable` via `ops.ExecFixedArgv` before `backlogit shipment ship` and running `close-bundle` exclusively on an attached process lineage eliminates the 10-second `git merge-base --is-ancestor` stall observed on Windows under `DETACHED_PROCESS`.
* **Circular-Import-Free Session & Shaper Architecture**:
  * `internal/ops` exports `AcquireOSLockFileInRoot` (`U3.1a`), `internal/session` (`U3.1b`) imports `internal/ops` (for `.admission.lease.lock` and `PhaseCapabilityCache` `.gsd/runtime/capability-health-cache.json` reuse), `internal/shipmentclose` (`CheckRecordedProcessLiveness` / `IsProcessAlive`), and `internal/outputshape` (`EstimateTokens` for the `<= 320`-token brief cap), while `shipmentclose.CloseBundleOptions` accepts an injected `SessionTransitionFunc` (`MarkInBranchClosed` vs `Release`) wired in `internal/cli/workflow_cmd.go` — avoiding any `session <-> shipmentclose` cycle and avoiding duplicated OS syscall code.

---

## Options Evaluated

### Option A: Partial Wave 3 Absorption (Go CLI Slices Only; Defer `74AF1E14` Templates & `gsd shape` CLI to Wave 4)

Implement `internal/session`, `internal/shipmentclose/close_bundle.go`, `52C8BF78`, and `internal/tokenomics` in Wave 3, but leave `_ship` / `pr-lifecycle` / `operational-closure` templates on the two-PR `post-merge/*` workflow and leave `outputshape` unexposed on the CLI until Wave 4.

* **Pros**: Smaller Wave 3 diff; touches zero `.tmpl` files in Wave 3.
* **Cons**:
  * Directly contradicts explicit operator steering requiring full `74AF1E14` and full tokenizer/shaper + TOON integration in Wave 3.
  * Forces Wave 3 itself (and early Wave 4) to keep paying the multi-hour second closure PR tax and leaves `internal/outputshape` with zero live agent/CLI adoption for another entire shipment.
* **Effort**: Medium | **Fit**: Rejected (violates operator steering and delays high-leverage closure/shaper ROI).

### Option B: In-Branch Closure Only, Retiring Post-Merge Closure Support Completely

Replace `-post-merge-closure.md` and `--merge-sha` outright with single-branch `--anchor-sha` closure across both `combined` and `split` modes.

* **Pros**: Single closure code path.
* **Cons**:
  * Breaks `workflow.pr_mode: "split"` customers and historical post-merge closure validation (`61` committed `*-post-merge-closure.md` artifacts in `docs/closure/`), violating backward compatibility (`D4`, `167-F`).
* **Effort**: Medium | **Fit**: Poor (regresses `split` mode and historical corpus).

### Option C: Full End-to-End Wave 3 Delivery — Dual-Mode (`in_branch` + `post_merge`) Closure Architecture (`74AF1E14`), Full `supersedes_run_id` Lineage (`52C8BF78`), `gsd session` + `gsd workflow` + `gsd tokenomics`, First-Class `gsd shape`/`gsd tokenize` CLI & Homogeneous Workflow Template+Mirror Alignment (Selected)

Deliver all Wave 3 runtime primitives plus complete `74AF1E14` (`Phase 1` Draft PR -> `Phase 2` In-Branch Closure -> `Phase 3` `gh pr ready` + single `--merge` in `combined` mode, with `post_merge` preserved for `split` mode), `52C8BF78`, and first-class `gsd shape` / `gsd tokenize` + `--format toon` wiring across Go packages and workflow templates/mirrors, while keeping Wave 4's `STE-Pro-Max` 35–50% prose diet, `--lean` frontmatter tool pruning, `applyTo` narrowing, `SkillC` gate, and `testdrive` pack cleanly reserved for Wave 4.

* **Pros**:
  * Honors 100% of operator steering and retires both `74AF1E14` and `52C8BF78` cleanly at Wave 3 closure.
  * Achieves `1 Shipment == 1 Branch == 1 PR == 1 Merge` immediately for `combined` mode while preserving `split` mode and all `61` historical `*-post-merge-closure.md` artifacts.
  * Activates `internal/outputshape` and `internal/toon` across CLI (`gsd shape`, `gsd tokenize`, `gsd workflow`, `gsd session`, `gsd tokenomics`), `test-graph`, and installed `.github/` agents/skills immediately.
* **Cons**: Touches both Go runtime packages and `11` workflow policy/agent/skill/prompt template+mirror pairs, mitigated by strict width isolation (`9` Go tasks with `<= 3` files each + `1` pure `harness-surface:none`, `batch-homogeneity:mechanical` template+mirror+manifest batch `U3.4a` of `23 <= 25` non-Go files + `1` Go contract-test unit `U3.4b`).
* **Effort**: Medium-High | **Fit**: Optimal.

---

## Trade-off Comparison

| Criterion | Option A: Partial Go-Only | Option B: Replace Post-Merge Outright | Option C: Full Dual-Mode `74AF1E14` + `52C8BF78` + Shaper/TOON End-to-End |
|---|---|---|---|
| **Operator Steering Compliance** | Fails (`74AF1E14` split across waves; shaper unwired in templates) | Partial | **100% Compliant** |
| **`combined` Mode PR Count** | Still 2 PRs (`feat/*` + `post-merge/*`) | 1 PR | **1 PR (`Draft -> In-Branch Closure -> Ready -> Merge`)** |
| **`split` Mode & Historical Compatibility** | Preserved | Broken | **100% Preserved** |
| **Live Shaper & TOON Compounding** | Internal library only | Partial | **First-class CLI + Receipts + Templates** |
| **`ART-02` & Width Isolation** | Clean | Clean | **100% Clean (`<= 3` files/Go task; `1` mechanical template batch)** |

---

## Decision

Adopt **Option C** and promote directly to `docs/plans/2026-11-25-wave3-session-lease-and-workflow-composites-plan.md`:

1. **`U3.1a` & `U3.1b` (`internal/ops` + `internal/session`)**: Export `ops.AcquireOSLockFileInRoot`, enforce workspace-locked session leases (`.gsd/runtime/sessions/{shipment_id}.json` under `.admission.lease.lock`, `SESSION_ALREADY_ACTIVE`, `MULTI_SHIPMENT_SESSION_REUSE`, `OTHER_SHIPMENT_SESSION_ACTIVE`, `Waza` `attempt++` checkpoint-attested `Resume`), emit `<= 320`-token (`outputshape.EstimateTokens`) `.gsd/runtime/shipment-brief.md` strictly on `attempt == 1`, and project `CAPABILITY_HEALTH:` headers from canonical `ops.PhaseCapabilityCache` (`.gsd/runtime/capability-health-cache.json`, `R6.1`).
2. **`U3.2a` & `U3.2d` (`internal/gates`, `internal/detectors/doc`, `internal/checkpoint`)**: Mode-aware pure byte validator `ValidateClosureBundleBytes` for `{shipment_id}-{feature_id}-closure.md` (`closure_mode: "in_branch"`, 40-hex `last_code_affecting_head`, `merge_commit_sha: null`, nested `post_close.postcondition_verdict == "pass"`) alongside `-post-merge-closure.md`, merged-tree `VerifyCheckpointTerminalCondition`, and branch-bound anti-spoofing `topology.go` `combined`-mode support.
3. **`U3.2b` (`internal/shipmentclose`)**: Pre-spawn fail-closed `52C8BF78` `supersedes_run_id` preservation across all transitions; attached `PrewriteCommitGraph` (`git commit-graph write --reachable`); pair-locked journaled `P-015` verify-after-each `SAFE_CLOSE`; per-closure approval-gated `--allow-cascade` + `O_EXCL` `--reanchor-in-branch` `RunCloseBundle` (`< 15s` via `SessionTransitionFunc`); and `CheckCompactContextThresholds` (`R6.2`).
4. **`U3.3a` (`internal/tokenomics` + `internal/testgraph`)**: Producer-backed zero-LLM `tokenomics` ledger (`Waza` single-count session billing with `EpochID` deduplication and `EvidenceClass: "unavailable"` fallback, `shaper_tokens_saved`, `toon_tokens_saved`) and integer nearest-rank `P50`/`P90`/`P99` `.gsd/runtime/test-durations.tsv` exporter consumed by `testgraph.RunSelectiveSinceContext` (`ops.ExecFixedArgv`).
5. **`U3.2c`, `U3.2e` & `U3.3b` (`internal/cli`)**: Wire `gsd shape` (`gsd format shape`), `gsd tokenize`, `gsd workflow {task-finish,pre-pr,rubber-duck-receipt}` (mandatory `--session-id`/`GSD_SESSION_ID` verification, pre-`Shape` `Redact`, diff-bound receipts), `gsd shipment close-bundle`, `gsd compact-context --check`, updated `gsd gate closure-evidence`, `gsd session {acquire,resume,verify,status,record-usage,release,brief,capability-health}`, and `gsd tokenomics` — keeping `--json` and `raw` pipes byte-identical (`FM-3`) and `.mcp.json` untouched (`P-011`).
6. **`U3.4a` & `U3.4b` (Domain-Pure Homogeneous Template + Mirror Batch + Contract Tests)**: Update `workflow-policies.md` (`P-001`, `P-007`, `P-010`, `P-015`, `P-020`, `P-021 C5`, `Amendment Log 1.49.0`), `_orchestrator`, `_stage`, `_ship`, `build-feature`, `pr-lifecycle`, `operational-closure`, `shipment-reconcile`, `compact-context`, `gsd-dark-mode` skill, and `gsd-dark-mode.prompt.md` (`23` non-Go files in `U3.4a`) + `workflow_refactor_contract_test.go` (`1` Go file in `U3.4b`), keeping Wave 4's `STE-Pro-Max` diet, `--lean` tools, `applyTo` narrowing, `SkillC`, and `testdrive` pack strictly reserved for Wave 4.
7. **Stash Provenance & Retirement**: Manifest-bind both `74AF1E14` and `52C8BF78` (`source_stash_ids` / member `source_stash_id`) for Wave 3 closure retirement while keeping `947C9FD0` and `E547CB70` active in `.backlogit/stash.jsonl` until Wave 4 closure.
