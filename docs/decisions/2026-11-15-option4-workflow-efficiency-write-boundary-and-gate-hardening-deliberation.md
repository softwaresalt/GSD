---
title: "Wave 2 (Option 4) Deliberation: Workflow Efficiency Write-Boundary Producer Contract (EF9402A4 R12/R14/R5) and Gate, Checkpoint & Review-Recorder Hardening"
description: "Stage deliberation synthesizing Wave 2 (Option 4) of EF9402A4 (R12 write-boundary producer contract, R14 line-ending preflight classification and elapsed_ms, R5 baseline state partitioning) alongside gate, checkpoint, and review-recorder security hardening (08ED26C7, DDB1E557, D0D3CA90, 712B7D3C, 587D82C1, 1211C319) into Feature 235-F / Shipment 242-S, plus P-021 C5/C6 duplicate scan and late-identifier reconciliation across 231-S, 236-S, and 241-S follow-ups."
topic: "How should gsd stage Wave 2 (Option 4) of EF9402A4 (R12, R14, R5) together with gate audit hard-link refusal (08ED26C7), handle-bound review-recorder reads (DDB1E557), checkpoint pre-resolve digest verification (D0D3CA90 + 3097EAF1 baseRef validation), and copilot-review same-HEAD freshness and documentation alignment (712B7D3C, 587D82C1, 1211C319) into Feature 235-F / Shipment 242-S?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-15"
source_stash:
  - "EF9402A4"
  - "08ED26C7"
  - "DDB1E557"
  - "D0D3CA90"
  - "712B7D3C"
  - "587D82C1"
  - "1211C319"
linked_artifacts:
  - "docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md"
  - "docs/plans/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan.md"
  - "docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md"
  - "docs/closure/231-S-224-F-post-merge-closure.md"
  - "docs/closure/236-S-229-F-post-merge-closure.md"
  - "docs/closure/241-S-234-F-post-merge-closure.md"
  - "docs/closure/runtime-verification-241-s-2026-11-14.md"
tags:
  - "ef9402a4"
  - "line-endings"
  - "atomic-write"
  - "leaf-diff"
  - "force-audit"
  - "reviewrecord"
  - "checkpoint-finalize"
  - "copilot-review"
  - "p-021"
---

# Wave 2 (Option 4) Deliberation: Workflow Efficiency Write-Boundary Producer Contract (`EF9402A4` `R12`/`R14`/`R5`) and Gate, Checkpoint & Review-Recorder Hardening (`235-F` / `242-S`)

## 1. Context & Problem Frame

With Shipment `241-S` (`234-F`) merged (`PR #98`, merge commit `c2f5f55bbe5fe8c94383a527df779a51beacc038`, `last_code_affecting_head` `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`), closed (`PR #99`, `bf48a13915bbe5cd36578e00bd18485da09ac949`, `docs/closure/241-S-234-F-post-merge-closure.md`, `closure_status: READY`, `compaction_status: done`), and archived (`archived_status: shipped`), the next cohesive release unit (**Wave 2 / Option 4**) stages **Feature `235-F` / Shipment `242-S`** (wired with a `blocks` dependency on `241-S`).

This release unit delivers two tightly aligned tracks across `internal/ops`, `internal/gates`, `internal/checkpoint`, `internal/cli`, and `docs/copilot-review-gate.md`:

1. **Track 1 — `EF9402A4` Wave 2 Workflow Efficiency & Line-Ending Write-Boundary Producer Contract (`R12`, `R14`, `R5`)**:
   - **`R12` (Deterministic Write-Boundary Producer Contract)**:
     `internal/ops/atomicwrite.go` currently provides `NormalizeManagedTextBytes` and `AtomicWriteNormalizedText` (which strip UTF-8 BOM `0xEFBBBF` and replace `\r\n` with `\n`), while `R11`/`R12` in `docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md` require an explicit 4-class path classifier (`managed-lf`, `managed-crlf-exception`, `unmanaged`, `binary-raw`) and a canonical write-boundary producer (`NormalizeManagedTextBytesForPath` / `AtomicWriteManagedText`) that:
     * for `managed-lf`: strips UTF-8 BOM (`0xEFBBBF`), normalizes both `CRLF` (`\r\n`) and lone `CR` (`\r`) to `LF` (`\n`), and ensures a single trailing `LF` (`\n`) when non-empty;
     * for `managed-crlf-exception` (`.bat`/`.cmd`): strips UTF-8 BOM (`0xEFBBBF`), normalizes `CRLF`/`CR`/`LF` to `CRLF` (`\r\n`), and ensures a single trailing `CRLF` (`\r\n`) when non-empty;
     * for `unmanaged` (`.patch`, `.raw`, `.golden`, historical `archive/checkpoints/**`) and `binary-raw` (binary extensions, invalid UTF-8, or NUL bytes): leaves bytes `100%` untouched (`0` byte mutations);
     * wires managed JSON/YAML/Markdown producers (`writeWorktreeBaseline` in `internal/gates/worktree.go` and `RecordReviewResult` / `restoreManifest` in `internal/ops/reviewrecord.go`) to emit `0` `0x0D0A` sequences and `0` `0xEFBBBF` BOM headers on `managed-lf` outputs while keeping `NormalizeManagedTextBytes` backward-compatible for partial-buffer callers in `caswrite_test.go`.
   - **`R14` (Fast Non-Mutating Newline/Encoding Preflight)**:
     `internal/gates/line_endings.go` (`EvaluateLineEndingPreflight` / `gsd gate line-endings`) currently inspects files with an inline extension switch and reports `crlf_count`, `mixed_newline_count`, and `bom_count` without exporting the `R11` path classifier (`ClassifyManagedTextPath(relPath string, sample []byte) ManagedTextClass`) or recording `elapsed_ms` and `scanned_count` in `LineEndingPreflightReport` to verify against the `<= 30s` benchmark target (`R14`).
   - **`R5` (Owned Execution State & Baseline Partitioning)**:
     `internal/gates/leaf_diff.go` (`CaptureLeafDispatchSnapshot`, `ComputeLeafDelta`, `VerifyLeafSurfaceBounds`) captures the pre-dispatch snapshot (`pre_dispatch_state -> post_leaf_state`), and needs an explicit exported baseline partitioner (`PartitionLeafBaselineState`) and comprehensive regression proof covering both (a) a workspace seeded with `15` tracked modified and `59` untracked preserved baseline artifacts alongside concurrent caller operational writes (`.backlogit/queue/**`, `.backlogit/hooks_queue.jsonl`, `.backlogit/logs/**`, `.backlogit/checkpoints/**`) passing read-only and scoped-write leaves with `0` false attributions and `100%` detection of any `+1` unauthorized modified, deleted, staged, or untracked file, and (b) the `211.015-T` counterexample where a leaf that subsequently modifies even `1` byte of a caller-touched file (`.backlogit/queue/211.015-T.md` or `.backlogit/hooks_queue.jsonl`) after `CaptureLeafDispatchSnapshot` fails closed with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`.
   - **Epic Retention Rule**: Parent epic `EF9402A4` remains **ACTIVE** in `.backlogit/stash.jsonl` for subsequent waves (`R1`, `R2`–`R4`, `R6`–`R10`, `R17`–`R19`), with an append-only Stage triage annotation recording that `R12`, `R14`, and `R5` are staged in `235-F` / `242-S` (alongside Wave 1 `237-S` / `230-F` which delivered `R11`/`R13`/`R15`/`R16` checksum/containment/sync-main foundations).

2. **Track 2 — Gate, Checkpoint & Review-Recorder Security Hardening (`08ED26C7`, `DDB1E557`, `D0D3CA90` + `3097EAF1` `baseRef`, `712B7D3C`, `587D82C1`, `1211C319`)**:
   - **`08ED26C7` (Gate Force-Audit Writer Hard-Link Leaf Refusal)**:
     `appendAuditJSONL` in `internal/gates/force_audit.go` (shared by `AppendCopilotReviewForceAudit` for `.gsd/gates/copilot-review-force.jsonl` and `AppendForceAudit` for `.gsd/gates/pipeline-topology-force.jsonl`) verifies `os.Lstat`, `f.Stat()`, `IsRegular()`, `IsSymlinkOrReparsePoint`, and `os.SameFile(info, leafInfo)`, but does not check hard-link count (`nlink > 1`). A hard link planted at `.gsd/gates/*-force.jsonl` pointing to a writable regular file outside the workspace passes `Lstat`/`SameFile` and allows an authorized override to append JSONL outside the workspace.
   - **`DDB1E557` (Cross-Platform Handle-Bound Single-Link Review-Recorder Reads)**:
     `internal/ops/reviewrecord.go` (`prepareRecording`, `RecoverReviewRecording`, `resolveReviewDocLayout`), `internal/ops/reviewvalidate.go` (`ReadReviewManifest`), `internal/ops/reviewconsumers.go` (`readBounded`), and `internal/ops/reviewops.go` (`resolveBodyFile` / `ReviewRecordResultSpec`) currently validate paths via `os.Lstat` / `os.Stat` and then perform a separate path-based `os.ReadFile(p)`, leaving a path-replacement TOCTOU window and accepting hard-link aliases (`nlink > 1`) to disallowed sources (such as a hard link under `.gsd/scratch/body.md` aliasing a sensitive file or recording target).
   - **`D0D3CA90` + `3097EAF1` `baseRef` (Checkpoint Pre-Resolve Handle-Bound Digest Guard & Case (b) `baseRef` Validation)**:
     `AutoFinalizeCheckpointWithCAS` in `internal/checkpoint/finalize.go` checks `ops.CaptureFilePreState` after acquiring `.gsd/runtime/checkpoint-finalize.lock`, but needs a dedicated handle-bound single-link pre-resolve verifier (`VerifyCheckpointUnchangedBeforeResolve`) that opens `.backlogit/checkpoints/<filename>` without following symlinks, rejects hard-linked checkpoints (`nlink > 1`), verifies post-open `os.Lstat` + `os.SameFile` and `expected_sha256` equality, and confirms non-blocking harness classification and `active` owner match immediately before invoking `backlogit checkpoint resolve <filename>`. In addition, `VerifyCheckpointTerminalCondition` Case (b) (`internal/checkpoint/finalize.go:349-355`) must validate `baseRef` with `gates.ValidateBranchShortName(baseRef)`, `!gates.IsOptionLike(baseRef)`, and `!strings.Contains(baseRef, ":")` before constructing `"origin/" + baseRef + ":" + closureRelSlash` (`3097EAF1`).
   - **`712B7D3C`, `587D82C1` & `1211C319` (`copilot-review` Same-HEAD State Freshness, Verifier Trust Boundary, and `docs/copilot-review-gate.md` Alignment)**:
     `EvaluateReviewPayload` in `internal/gates/copilot_review.go` marks `currentHeadReviewed = true` if any completed Copilot review matches `headRefOid`, even when a newer Copilot review on that same `headRefOid` is `PENDING` or the latest Copilot review on `headRefOid` was `DISMISSED` without a subsequent completed review, and `RunGhGraphQLReviewCheckContext` / `RunGhReviewCheckContext` need deterministic same-HEAD review/thread/comment state freshness verification (`VerifySameHeadReviewStateFreshness`) so any same-HEAD review or thread transition is caught without trusting stale state. Meanwhile, `docs/copilot-review-gate.md` (`1211C319`, `712B7D3C`, `587D82C1`, plus dead link `9749EC1C`) still documents association-only disposition trust, omits `--operator-reason`, cites the old `.gsd/gates/copilot-review-force-audit.log` path instead of `.gsd/gates/copilot-review-force.jsonl`, and needs explicit sections for the CI verifier trust boundary (`712B7D3C`) and event-driven same-HEAD re-evaluation (`587D82C1`).

---

## 2. P-021 C5/C6 Triage: Unconditional Duplicate Detection (A) & Late-Identifier Reconciliation (B)

Per `_stage.agent.md` Step 1 (`Deferred-Expansion Triage Obligations`, P-021 C5/C6), Stage executed both mandatory obligations across all scoped entries (`EF9402A4`, `08ED26C7`, `DDB1E557`, `D0D3CA90`, `712B7D3C`, `587D82C1`, `1211C319`) and the four `241-S` follow-up entries (`716A4D73`, `3097EAF1`, `B48A155F`, `60FD0764`):

### 2.1 Obligation (A): Unconditional Duplicate Scan Outcome (`CLEAN DUPLICATE SCAN`)

Stage scanned all **342 active entries** in `.backlogit/stash.jsonl` and all **177 archived entries** in `.backlogit/archive/stash.jsonl` (**519 total stash records**). Every entry in scope and in the `241-S` follow-up set is a unique expansion with **zero duplicates found (`CLEAN DUPLICATE SCAN`)**:

| Stash ID | Kind / Priority | Nearest Neighbor(s) Examined | Duplicate Scan Outcome & Discrimination |
|---|---|---|---|
| `EF9402A4` | `epic` / `high` | `DEF97955` (archived in `236-S`) | **CLEAN DUPLICATE SCAN** — `EF9402A4` is the canonical `R1`–`R19` product-spec epic (`docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md`), retained active across waves. |
| `08ED26C7` | `bug` / `high` | `03D7E481` (archived in `240-S`), `DDB1E557` (active) | **CLEAN DUPLICATE SCAN** — `08ED26C7` targets `appendAuditJSONL` in `internal/gates/force_audit.go`; `03D7E481` targeted `.review.lock` in `internal/ops/reviewlock_*.go` and `DDB1E557` targets review-recorder read sources. |
| `DDB1E557` | `task` / `high` | `8A8409A3` (active, `225-S`), `03D7E481` (archived) | **CLEAN DUPLICATE SCAN** — `DDB1E557` targets cross-platform handle-bound single-link (`nlink == 1`) no-follow reads in `internal/ops/reviewrecord.go`, `reviewvalidate.go`, `reviewops.go`, and `reviewconsumers.go`. |
| `D0D3CA90` | `bug` / `high` | `21B5E77E` (archived in `236-S`) | **CLEAN DUPLICATE SCAN** — `D0D3CA90` targets pre-resolve expected-content digest verification before `backlogit checkpoint resolve` in `internal/checkpoint/finalize.go`, whereas `21B5E77E` covered `ClosureArtifactComplete` and `ResolveClosureDir`. |
| `712B7D3C` | `task` / `high` | `587D82C1` (active), `1211C319` (active) | **CLEAN DUPLICATE SCAN** — `712B7D3C` covers the CI Copilot review verifier trust boundary; `587D82C1` covers same-HEAD state freshness and re-evaluation; `1211C319` covers `docs/copilot-review-gate.md` alignment with `231-S`. |
| `587D82C1` | `task` / `high` | `712B7D3C` (active), `1211C319` (active) | **CLEAN DUPLICATE SCAN** — Distinct aspect (`copilot-review` same-HEAD review/thread state freshness and re-evaluation). |
| `1211C319` | `task` / `medium` | `9749EC1C` (active, `208-S`) | **CLEAN DUPLICATE SCAN** — `1211C319` reconciles `docs/copilot-review-gate.md` with `231-S` effective-permission disposition, `--operator-reason`, and `.gsd/gates/copilot-review-force.jsonl`; `9749EC1C` is a dead-link repair in the same file (which we also fix in `U10`!). |
| `716A4D73` | `task` / `medium` | `9111AF8C` (active, `230-S`) | **CLEAN DUPLICATE SCAN** — `716A4D73` routes `RunClassifyOnly`/`RunCascadeClose`/`RecoverCascadeClose` (`internal/shipmentclose/workflow.go:406,733,1515`) through `loadEvidenceRecordMap` and `shipment_id`/`feature_id` verification; `9111AF8C` item 3 bounded `loadEvidenceRecordMap` itself via `readTrustedJSON`. |
| `3097EAF1` | `task` / `low` | `21B5E77E` (archived in `236-S`) | **CLEAN DUPLICATE SCAN** — `3097EAF1` covers `bundle.IsZipPath`/`openZipBundle` leaf checks, `docsonlycheck.go` `linkInPath`, and `VerifyCheckpointTerminalCondition` Case (b) `baseRef` validation (the `baseRef` validation is consumed in `U8` / `235.008-T` of this shipment). |
| `B48A155F` | `task` / `low` | `D83C5802` (archived in `241-S`) | **CLEAN DUPLICATE SCAN** — `B48A155F` gates `par01ResolveTemplateRoot` in-workspace `templates/` detection on GSD markers and surfaces `bundle.Open(homeAbs)` errors in `VerifyWorkspaceMap`. |
| `60FD0764` | `task` / `low` | `46D31390` (archived in `241-S`) | **CLEAN DUPLICATE SCAN** — `60FD0764` covers pre-existing `install-harness/SKILL.md:513` table split, `_orchestrator.agent.md:9-10` frontmatter routes, and `_orchestrator.agent.md.tmpl:116,589` footer naming. |

### 2.2 Obligation (B): Mandatory Late-Identifier Reconciliation Outcome

Stage recovered late identifiers from `docs/closure/231-S-224-F-post-merge-closure.md`, `docs/closure/236-S-229-F-post-merge-closure.md`, `docs/closure/241-S-234-F-post-merge-closure.md`, and `docs/closure/runtime-verification-241-s-2026-11-14.md` and updated all 10 DSE stash entries in place via `.\.bin\backlogit.exe --cwd C:\Source\GitHub\GSD --no-update-check stash edit <id> --text <text> --jsonrpc`:

| Stash ID | Originating Shipment | Late Identifiers Reconciled in `.backlogit/stash.jsonl` |
|---|---|---|
| `08ED26C7` | `231-S` (`224-F`, `224.005-T`) | Reconciled `PR #71`, merge commit `d91364be595b279c952b6bc7ad5e60dcd8db27e5`, `last_code_affecting_head` `793199fc9d2aec6834d5a0b8ba40ecd91868e3ea`, Copilot review `PRR_kwDOVWDC_s8AAAABVVV2Tw` / `databaseId` `5726631503`, and closure `docs/closure/231-S-224-F-post-merge-closure.md`; `review-thread ID: N/A` stands as truthful terminal record (threadless review-body finding). |
| `DDB1E557` | `231-S` (`224-F`, `224.004-T`) | Reconciled `PR #71`, task commit `b62be1b`, merge commit `d91364be595b279c952b6bc7ad5e60dcd8db27e5`, `last_code_affecting_head` `793199fc9d2aec6834d5a0b8ba40ecd91868e3ea`, closure `docs/closure/231-S-224-F-post-merge-closure.md`, and `DISCOVERY-STATUS: RECONCILED`; `review-thread: N/A` stands as truthful terminal record (pre-PR local review). |
| `D0D3CA90` | `236-S` (`229-F`, `229.006-T`) | Reconciled `PR #76`, task commit `45d688f`, merge commit `16c63f74d66fbe9a6226c2744a21470845affd82`, `last_code_affecting_head` `abe296a9e47e8e3877997238469efb7355d88265`, closure `docs/closure/236-S-229-F-post-merge-closure.md`, and `DISCOVERY-STATUS: RECONCILED`; `review-thread=N/A` stands as truthful terminal record (pre-PR local review). |
| `712B7D3C` | `231-S` (`224-F`, `224.005-T`) | Reconciled `PR #71`, task commits `1327a6c` & `815dbc4`, merge commit `d91364be595b279c952b6bc7ad5e60dcd8db27e5`, `last_code_affecting_head` `793199fc9d2aec6834d5a0b8ba40ecd91868e3ea`, closure `docs/closure/231-S-224-F-post-merge-closure.md`, and `DISCOVERY-STATUS: RECONCILED`; `review-thread: N/A` stands as truthful terminal record. |
| `587D82C1` | `231-S` (`224-F`, `224.005-T`) | Reconciled `PR #71`, task commits `1327a6c` & `815dbc4`, merge commit `d91364be595b279c952b6bc7ad5e60dcd8db27e5`, `last_code_affecting_head` `793199fc9d2aec6834d5a0b8ba40ecd91868e3ea`, closure `docs/closure/231-S-224-F-post-merge-closure.md`, and `DISCOVERY-STATUS: RECONCILED`; `review-thread: N/A` stands as truthful terminal record. |
| `1211C319` | `231-S` (`224-F`, `224.005-T`) | Reconciled `PR #71`, task commits `1327a6c` & `815dbc4`, merge commit `d91364be595b279c952b6bc7ad5e60dcd8db27e5`, `last_code_affecting_head` `793199fc9d2aec6834d5a0b8ba40ecd91868e3ea`, closure `docs/closure/231-S-224-F-post-merge-closure.md`, and `DISCOVERY-STATUS: RECONCILED`; `review-thread: N/A` stands as truthful terminal record. |
| `716A4D73` | `241-S` (`234-F`, `234.009-T`) | Reconciled `pr=#98`, merge commit `c2f5f55bbe5fe8c94383a527df779a51beacc038`, `last_code_affecting_head` `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`, reviewed feature head `ee9bc12a45de526721bb73c2bf9d52472899de8a`, closure `docs/closure/241-S-234-F-post-merge-closure.md`, runtime evidence `docs/closure/runtime-verification-241-s-2026-11-14.md`, and post-fix line numbers `internal/shipmentclose/workflow.go:406,733,1515` (from `366,672,1480`); `thread=N/A` stands as truthful terminal record. Retained active in stash for future wave. |
| `3097EAF1` | `241-S` (`234-F`, `234.016-T`) | Reconciled `pr=#98`, merge commit `c2f5f55bbe5fe8c94383a527df779a51beacc038`, `last_code_affecting_head` `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`, reviewed feature head `ee9bc12a45de526721bb73c2bf9d52472899de8a`, closure `docs/closure/241-S-234-F-post-merge-closure.md`, and noted that Case (b) `baseRef` validation in `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go`) is consumed in `235-F` / `242-S` (`U8`), while `bundle.go` and `docsonlycheck.go` items remain active in `3097EAF1`. |
| `B48A155F` | `241-S` (`234-F`, `234.001-T`) | Reconciled `pr=#98`, merge commit `c2f5f55bbe5fe8c94383a527df779a51beacc038`, `last_code_affecting_head` `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`, reviewed feature head `ee9bc12a45de526721bb73c2bf9d52472899de8a`, and closure `docs/closure/241-S-234-F-post-merge-closure.md`; `thread=N/A` stands as truthful terminal record. Retained active in stash for future wave. |
| `60FD0764` | `241-S` (`234-F`, `234.007-T`) | Reconciled `pr=#98`, merge commit `c2f5f55bbe5fe8c94383a527df779a51beacc038`, `last_code_affecting_head` `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`, reviewed feature head `ee9bc12a45de526721bb73c2bf9d52472899de8a`, and closure `docs/closure/241-S-234-F-post-merge-closure.md`; `thread=N/A` stands as truthful terminal record. Retained active in stash for future wave. |

---

## 3. Architectural Decisions (`D1`–`D6`)

### `D1` — Canonical Managed-Text Classification & Write-Boundary Producer Contract (`EF9402A4` `R11`/`R12`)

* **Options Considered**:
  1. *Mutate existing `NormalizeManagedTextBytes` in place to append a trailing newline on every call*: Risks breaking partial-buffer callers and existing CAS tests (`TestCASCooperatingWritersRecomputeAfterLockContention` expecting `"base12"` and `"external!"`).
  2. *Introduce explicit `ManagedTextClass` (`managed-lf`, `managed-crlf-exception`, `unmanaged`, `binary-raw`), `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass`, `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`, and `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` in `internal/ops/atomicwrite.go` while keeping `NormalizeManagedTextBytes` compatible for partial buffers*: Satisfies `R11` and `R12` cleanly without breaking any existing caller.
* **Decision (`D1`)**: Adopt **Option 2** (`U1` / `235.001-T`):
  - Define `type ManagedTextClass string` in `internal/ops/atomicwrite.go` with constants:
    * `ManagedTextLF ManagedTextClass = "managed-lf"`
    * `ManagedTextCRLFException ManagedTextClass = "managed-crlf-exception"`
    * `ManagedTextUnmanaged ManagedTextClass = "unmanaged"`
    * `ManagedTextBinaryRaw ManagedTextClass = "binary-raw"`
  - `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass`:
    * Returns `ManagedTextUnmanaged` FIRST when the lowercase extension is `.patch`, `.raw`, or `.golden`, or the slash-normalized path is under an immutable archive/checkpoint tree (`archive/checkpoints/`, `.backlogit/archive/checkpoints/`, `.backlog/archive/checkpoints/`), so arbitrary `.raw`/`.golden` payloads classify as `ManagedTextUnmanaged` before any UTF-8/NUL check.
    * Returns `ManagedTextBinaryRaw` when the lowercase extension is a binary format (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.pdf`, `.zip`, `.gz`, `.exe`, `.dll`, `.so`, `.a`, `.o`, `.wasm`, `.woff`, `.woff2`, `.ttf`, `.bin`, `.dat`, `.db`, `.sqlite`, `.sqlite3`) OR when `len(sample) > 0` and (`!utf8.Valid(sample)` || `bytes.IndexByte(sample, 0) >= 0`).
    * Returns `ManagedTextCRLFException` when the lowercase extension is `.bat` or `.cmd` (solving `EF9402A4` Open Question 1: only `.bat` and `.cmd` require `managed-crlf-exception` in the default `GSD` policy table; `.ps1` scripts in this repo are pinned to `LF` in `.gitattributes`).
    * Returns `ManagedTextLF` for all other paths.
  - `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`:
    * `ManagedTextBinaryRaw` or `ManagedTextUnmanaged`: returns `data` unchanged (`0` byte mutations).
    * `ManagedTextCRLFException`: strips leading UTF-8 BOM (`0xEFBBBF`), normalizes `\r\n` and lone `\r` to `\n`, converts `\n` to `\r\n`, and ensures a single trailing `\r\n` when `len(data) > 0`.
    * `ManagedTextLF`: strips leading UTF-8 BOM (`0xEFBBBF`), normalizes `\r\n` and lone `\r` to `\n`, and ensures a single trailing `\n` when `len(data) > 0`.
  - `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` normalizes `data` via `NormalizeManagedTextBytesForPath(path, data)` and writes atomically through `atomicWriteFuncChecked`.
  - Wire `writeWorktreeBaseline` (`internal/gates/worktree.go` in `U3`) and `RecordReviewResult` / `RecoverReviewRecording` (`internal/ops/reviewrecord.go` in `U6`, normalizing `p.artifactBody`, `p.manifestNew`, and `p.planNew` inside `prepareRecording` before constructing `reviewIntent` while keeping `restoreManifest` on `AtomicWriteFile` for byte-exact rollback) to write managed text via `AtomicWriteManagedText`.

### `D2` — Fast Non-Mutating Newline/Encoding Preflight with Path Classification & `elapsed_ms` (`EF9402A4` `R11`/`R14`)

* **Decision (`D2`)**: In `U2` (`235.002-T`, `internal/gates/line_endings.go` + `internal/gates/line_endings_test.go` + `internal/cli/cli.go`):
  - Export `ClassifyManagedTextPath(relPath string, sample []byte) ops.ManagedTextClass` in `internal/gates/line_endings.go` (delegating to `ops.ClassifyManagedTextForPath`) and re-export the four class constants (`ManagedTextLF`, `ManagedTextCRLFException`, `ManagedTextUnmanaged`, `ManagedTextBinaryRaw`).
  - Add `Class ops.ManagedTextClass` (`json:"class,omitempty"`) to `LineEndingFinding` and add `ElapsedMS int64` (`json:"elapsed_ms"`) and `ScannedCount int` (`json:"scanned_count"`) to `LineEndingPreflightReport` (confirming `EF9402A4` Open Question 3: `<= 30s` provisional target is tracked via `elapsed_ms`).
  - In `EvaluateLineEndingPreflight`: classify each candidate file via `ClassifyManagedTextPath(p, data)`; skip `ManagedTextBinaryRaw` and `ManagedTextUnmanaged` with zero mutations; for `ManagedTextCRLFException` (`.bat`/`.cmd`), set `Expected = "UTF-8 without BOM; CRLF permitted"`, flag UTF-8 BOM (`0xEFBBBF`) if present, and permit `CRLF`; for `ManagedTextLF`, flag UTF-8 BOM, `CRLF`, and mixed `LF`/`CRLF` (including lone `\r`).

### `D3` — Owned Execution State & Baseline Partitioning (`EF9402A4` `R5`)

* **Decision (`D3`)**: In `U3` (`235.003-T`, `internal/gates/leaf_diff.go` + `internal/gates/leaf_diff_test.go` + `internal/gates/worktree.go`):
  - Export `PartitionLeafBaselineState(pre *LeafDispatchSnapshot, callerOperationalPaths []string) (preservedTracked, preservedUntracked, callerOperational []string)` in `internal/gates/leaf_diff.go`:
    * Classifies any path in `pre.Paths` with a non-empty `StatusCode` (or untracked/ignored `.jsonl` entry) into:
      - `callerOperational` when the path matches caller lifecycle/claim/checkpoint/telemetry surfaces (`.backlogit/queue/`, `.backlogit/hooks_queue.jsonl`, `.backlogit/logs/`, `.backlogit/checkpoints/`, `.backlog/queue/`, `.backlog/hooks_queue.jsonl`, `.backlog/logs/`, `.backlog/checkpoints/`, or any caller-supplied `callerOperationalPaths`);
      - `preservedUntracked` when `StatusCode == "??"` or `StatusCode == "!!"` and not in `callerOperational`;
      - `preservedTracked` when `StatusCode != ""` (modified/staged tracked files) and not in `callerOperational`.
    * Returns sorted slices for deterministic inspection and proof reporting.
  - Prove in `TestLeafDiff_R5Preserved15Tracked59UntrackedAnd211015TCounterexample` (`internal/gates/leaf_diff_test.go`) that:
    1. A workspace seeded with `15` tracked modified and `59` untracked preserved baseline files plus caller claim/hook/checkpoint writes (`.backlogit/queue/211.015-T.md`, `.backlogit/hooks_queue.jsonl`, `.backlogit/checkpoints/cp.json`) before `CaptureLeafDispatchSnapshot` produces `len(preservedTracked) == 15`, `len(preservedUntracked) == 59`, `len(callerOperational) == 3`, passes both read-only and scoped-write leaves with `0` false `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halts, and detects `100%` of `+1` unauthorized modified, deleted, staged, or untracked files.
    2. In the `211.015-T` counterexample, if the leaf subsequently modifies even `1` byte of `.backlogit/queue/211.015-T.md` or `.backlogit/hooks_queue.jsonl` after `CaptureLeafDispatchSnapshot`, `ComputeLeafDelta` + `VerifyLeafSurfaceBounds` fails closed with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`.

### `D4` — Cross-Platform Single-Link Handle Verification & Review-Recorder / Audit Hardening (`08ED26C7`, `DDB1E557`)

* **Decision (`D4`)**: Shared cross-platform handle-bound link-count and no-follow read primitives across `internal/ops` and `internal/gates`:
  - **Primitive Layer (`U4` / `235.004-T`: `internal/ops/reviewlock_windows.go`, `internal/ops/reviewlock_unix.go`, `internal/ops/containment_test.go`)**:
    * Export `InspectRegularSingleLinkFile(f *os.File) error` (delegating to `inspectRegularSingleLinkFile(f)`, which verifies via `GetFileInformationByHandle` on Windows and `f.Stat()` + `syscall.Stat_t.Nlink` on Unix that `f` is a regular non-reparse file with `nlink == 1`, returning an error wrapping `ErrPathEscape` when `nlink > 1` or non-regular).
    * Export `ReadContainedReviewFile(absPath string, maxBytes int64) ([]byte, os.FileInfo, error)` across `reviewlock_windows.go` and `reviewlock_unix.go`:
      - Pre-checks `os.Lstat(absPath)` to reject symlinks, reparse points, and non-regular files before opening (`fs.ErrNotExist` is returned directly so callers can distinguish absent files).
      - Opens `absPath` read-only without following a leaf symlink or reparse point: on Windows via `syscall.CreateFile` with `syscall.GENERIC_READ`, `syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE`, `syscall.OPEN_EXISTING`, `syscall.FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint`; on Unix via `os.OpenFile(absPath, os.O_RDONLY|syscall.O_NOFOLLOW, 0)` (mapping `ELOOP`/`EMLINK` to `ErrPathEscape`).
      - Calls `InspectRegularSingleLinkFile(f)` on the open handle to reject reparse points, directories, and hard-link aliases (`nlink > 1`, wrapping `ErrPathEscape`).
      - Calls `f.Stat()` and post-open `os.Lstat(absPath)` and verifies `os.SameFile(fdStat, postLstat)` (preventing path-replacement races between `Lstat` and open).
      - Enforces `maxBytes` size bound (checking `fdStat.Size() > maxBytes` and reading from the verified handle `f` via `io.ReadAll(io.LimitReader(f, maxBytes+1))`, returning `fdStat` alongside sentinel `ErrReadContainedOversized` when `fdStat.Size() > maxBytes` or `int64(len(data)) > maxBytes` so `ReadReviewManifest` preserves `QuarantineOversized`, and never calling path-based `os.ReadFile`).
  - **Gate Audit Writer Layer (`U5` / `235.005-T`: `internal/gates/force_audit.go`, `internal/gates/force_audit_test.go` — `08ED26C7`)**:
    * Export `VerifyAuditFileSingleLink(f *os.File) error` in `internal/gates/force_audit.go` delegating to `ops.InspectRegularSingleLinkFile(f)` and call it inside `appendAuditJSONL` immediately after `os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)` and `f.Stat()` / `os.Lstat(path)` / `os.SameFile(info, leafInfo)`.
    * If the audit file has `nlink > 1`, `appendAuditJSONL` closes `f` without writing a single byte and returns an error (`force audit: audit file is multiply linked`), causing both `AppendCopilotReviewForceAudit` and `AppendForceAudit` to fail closed.
  - **Review Recorder & Manifest Reader Layer (`U6` / `235.006-T`: `internal/ops/reviewrecord.go`, `internal/ops/reviewvalidate.go`, `internal/ops/reviewrecord_test.go` — `DDB1E557` Part 1)**:
    * In `internal/ops/reviewvalidate.go` (`ReadReviewManifest`): replace `os.Stat(abs)` + `os.ReadFile(abs)` with `ReadContainedReviewSurface(abs, maxManifestBytes)`, mapping `fs.ErrNotExist` to `ReviewManifestResult{Absent: true}`, `errors.Is(err, ErrReadContainedOversized)` to `QuarantineOversized` (with `ByteLen: st.Size()`), and any `ErrPathEscape` (including `nlink > 1` hard-link aliases or symlink swaps) or read error to `QuarantineReadError`.
    * In `internal/ops/reviewrecord.go`: route plan, manifest, artifact, and intent-marker reads in `prepareRecording`, `RecoverReviewRecording`, and `recordInPlaceReviewResult` through `ReadContainedReviewSurface` (and verify single-link `nlink == 1` on existing plan/manifest targets before in-place recording), normalize `p.artifactBody`, `p.manifestNew`, and `p.planNew` via `NormalizeManagedTextBytesForPath` inside `prepareRecording` before constructing `reviewIntent`, and wire forward writes in `RecordReviewResult` and `RecoverReviewRecording` through `AtomicWriteManagedText` (`R12`) while keeping `restoreManifest` on `AtomicWriteFile` for byte-exact rollback.
  - **Review Operations `artifact_body_file` & `readBounded` Layer (`U7` / `235.007-T`: `internal/ops/reviewops.go`, `internal/ops/reviewconsumers.go`, `internal/ops/reviewops_test.go` — `DDB1E557` Part 2)**:
    * In `internal/ops/reviewconsumers.go`: update `readBounded(p string) ([]byte, error)` to delegate to `ReadContainedReviewFile(p, maxConsumerFileBytes)` so every bounded read in `ops` (including `DiscoverReviewVerdictConsumers`, `resolveReviewDocLayout` reading `.gsd/config.yaml`, and `ReviewRecordResultSpec` reading `artifact_body_file`) opens with no-follow, verifies `nlink == 1` and `os.SameFile`, and reads directly from the verified handle.
    * In `internal/ops/reviewops.go`: export `ReadAllowedArtifactBodyFile(root, bodyFile, planPath, manifestPath, artifactPath string) ([]byte, error)` combining `resolveBodyFile` and `readBounded`, and wire `ReviewRecordResultSpec` to call `ReadAllowedArtifactBodyFile`, returning `PATH_REJECTED` when ` errors.Is(err, ErrPathEscape)` (including when `artifact_body_file` is a hard link `nlink > 1` aliasing an allowed or disallowed file!).

### `D5` — Checkpoint Pre-Resolve Handle-Bound Digest Guard & Case (b) `baseRef` Validation (`D0D3CA90` + `3097EAF1`)

* **Decision (`D5`)**: In `U8` (`235.008-T`, `internal/checkpoint/finalize.go` + `internal/checkpoint/finalize_test.go`):
  - **Pre-Resolve Handle-Bound Digest Guard (`D0D3CA90`)**:
    * Export `VerifyCheckpointUnchangedBeforeResolve(workspace, filename, callerRole, expectedSHA256 string) (CheckpointRecord, error)` in `internal/checkpoint/finalize.go`.
    * It resolves `ckptPath` inside the workspace's backlog root (`checkpoints/<filename>`), reads `ckptPath` via `ops.ReadContainedReviewFile(ckptPath, 4<<20)` (enforcing no-follow leaf open, `nlink == 1` single-link check, and post-open `os.Lstat` + `os.SameFile`), computes the SHA-256 hex digest of the handle-read bytes, compares it against `expectedSHA256` (returning `fmt.Errorf("%w: checkpoint %s digest changed (got %s, expected %s)", ops.ErrCASConflict, filename, gotSHA, expectedSHA256)` on mismatch), runs `ClassifyBytes(rawBytes, OriginHarness)` (refusing any blocking record), decodes `CheckpointRecord`, and verifies `rec.Status == "active"` and `rec.Agent == callerRole`.
    * `AutoFinalizeCheckpointWithCAS` calls `VerifyCheckpointUnchangedBeforeResolve` under the `.gsd/runtime/checkpoint-finalize.lock` cooperating-writer lock immediately before invoking `backlogit checkpoint resolve <filename>`.
    * **Boundary Disposition of `D0D3CA90`**: Evaluating `D0D3CA90`'s explicit clause (*"A verified shared lock/CAS protocol or separately authorized writer exclusion may be evaluated by Stage"*), Stage concludes that combining GSD's cooperating-writer lock (`.gsd/runtime/checkpoint-finalize.lock`) with `VerifyCheckpointUnchangedBeforeResolve` (handle-bound single-link `nlink == 1` + `expected_sha256` verification immediately before `backlogit checkpoint resolve`) closes the GSD-side TOCTOU window and satisfies `D0D3CA90` without requiring an upstream `backlogit` CLI flag change. `D0D3CA90` is therefore **consumed and archived** in Step 5.6.
  - **Case (b) `baseRef` Validation (`3097EAF1`)**:
    * In `VerifyCheckpointTerminalCondition` Case (b) (`internal/checkpoint/finalize.go:349-355`), validate `baseRef` with:
      ```go
      if gates.ValidateBranchShortName(baseRef) != nil || gates.IsOptionLike(baseRef) || strings.Contains(baseRef, ":") {
          return TerminalProof{}, fmt.Errorf("checkpoint %s has invalid baseRefName %q", filename, baseRef)
      }
      ```
      before constructing `"origin/" + baseRef + ":" + closureRelSlash` in `git ls-tree` and `git show`. (The remaining `bundle.go` and `docsonlycheck.go` items in `3097EAF1` stay active in `.backlogit/stash.jsonl` for a future wave.)

### `D6` — `copilot-review` Same-HEAD State Freshness, Verifier Trust Boundary & Documentation Alignment (`712B7D3C`, `587D82C1`, `1211C319`, `9749EC1C`)

* **Decision (`D6`)**: Split cleanly into a Go gate task (`U9` / `235.009-T`, `labels: [harness-surface:harness-architect]`) and a P-002 docs-only reference task (`U10` / `235.010-T`, `labels: [harness-surface:none]`):
  - **`U9` (`235.009-T`: `internal/gates/copilot_review.go` + `internal/gates/copilot_review_test.go`)**:
    * Export `VerifySameHeadReviewStateFreshness(head string, copilotRequested bool, reviews, comments []map[string]any) (currentHeadReviewed, pendingOnSameHead bool, stateFingerprint string)` in `internal/gates/copilot_review.go`:
      - Scans `reviews` for Copilot-authored reviews whose `commit_oid` / `commit_id` matches `head` (case-insensitively):
        * Tracks whether any completed (`COMMENTED`, `CHANGES_REQUESTED`, `APPROVED`) review exists on `head`, and whether any `PENDING` or `DISMISSED` Copilot review without structured body findings (`len(ParseStructuredBodyFindingsWithAnchors(...)) == 0`) is the latest Copilot review on `head` after an earlier completed review (or when no completed review exists on `head`). When a completed review already exists on `head` and a non-completed (`PENDING`/`DISMISSED`) review on `head` carries structured body findings (as in `TestReviewGateNonCompletedBodyPermissionLookup`), `currentHeadReviewed` remains `true` so body-finding disposition (`UNDISPOSITIONED_BODY_FINDINGS` vs verified `PASS`) governs without breaking existing tests.
        * Sets `pendingOnSameHead = copilotRequested || (hasPendingReviewWithoutBodyFindingsOnHead && !latestOnHeadCompleted)`.
        * Sets `currentHeadReviewed = hasCompletedReviewOnHead && !pendingOnSameHead`.
      - Computes a deterministic SHA-256 `stateFingerprint` over `head`, `copilotRequested`, Copilot reviews (`id`, `database_id`, `state`, `commit_oid`, `body`), and Copilot inline thread comments (`id`, `database_id`, `thread_id`, `is_resolved`, `body`) so any same-HEAD review, thread, or body change produces a distinct fingerprint.
    * Wire `VerifySameHeadReviewStateFreshness` into `EvaluateReviewPayload` (and expose `StateFingerprint string` `json:"state_fingerprint,omitempty"` on `ReviewCheckResult` and `"state_fingerprint": result.StateFingerprint` in `FormatReviewReportJSON`), and extend the post-pagination re-check in `RunGhGraphQLReviewCheckContext` to compare the initial **page-0** `reviews` and `reviewThreads` snapshot (captured when `page == 0`) against the re-check's **page-0** `reviews` and `reviewThreads` (when `recheckPage == 0`), returning `WAITING_FOR_REVIEW` if a review or thread state on page 0 changed mid-query on the same `headRefOid`.
    * Add unit tests in `internal/gates/copilot_review_test.go` covering:
      1. `TestVerifySameHeadReviewStateFreshness_PendingOrDismissedSameHeadBlocks` (a `PENDING` or trailing `DISMISSED` Copilot review on the current `headRefOid` forces `WAITING_FOR_REVIEW` even when an earlier completed review existed on the same `headRefOid`).
      2. `TestVerifySameHeadReviewStateFreshness_FingerprintChangesOnThreadOrBodyTransition` (resolving/unresolving a thread or adding a review-body finding on the same `headRefOid` changes `StateFingerprint` and flips the gate verdict deterministically).
  - **`U10` (`235.010-T`: `docs/copilot-review-gate.md`, `labels: [harness-surface:none]`, P-002 docs-only route candidate)**:
    * Reconciles `docs/copilot-review-gate.md` with `1211C319`, `712B7D3C`, `587D82C1`, and `9749EC1C`:
      1. Adds `--operator-reason <reason>` / `--reason <reason>` to the CLI synopsis and flags table, documenting that `--force`, `--enforcement disabled`, and custom `--gh <path>` all require `--operator-reason` (>= 5 non-control characters) and write a durable single-line JSONL audit record to `.gsd/gates/copilot-review-force.jsonl` (`gates.CopilotReviewForceAuditRelPath`), failing closed (`AUDIT_FAILED`) if the audit file is unwritable, unterminated, symlinked, or multiply hard-linked (`nlink > 1`).
      2. Updates the **Disposition marker contract** and trust rationale to the `231-S` effective-permission contract: the comment author must be a `User`-typed (`__typename == "User"`, non-bot) repository `OWNER`, `MEMBER`, or `COLLABORATOR` whose effective repository permission (`repos/{owner}/{repo}/collaborators/{login}/permission`) is verified as `admin`, `maintain`, or `write` (failing closed with `VERIFY_FAILED` if permission cannot be verified), and documents real Copilot comment `databaseId` anchor verification (`#discussion_r<databaseId>`).
      3. Adds a **CI Verifier Trust Boundary (`712B7D3C`)** section explaining the trust boundary between PR-context CI runs (which execute branch code with job-scoped `GH_TOKEN` as an early signal) and authoritative P-014/P-018 pre-merge verification (which runs on the trusted Ship/operator host outside the PR workspace using `ResolveSafeGhBinary`, rejecting any `gh` binary inside `cwd` or `workspace`).
      4. Adds a **Same-HEAD Freshness & Re-Evaluation (`587D82C1`)** section documenting `VerifySameHeadReviewStateFreshness`, `state_fingerprint`, and event-driven re-evaluation when reviews or review threads change on the same `headRefOid` without a new push.
      5. Replaces the two dead links to `decisions/2026-07-09-copilot-review-merge-gate-deliberation.md` and `plans/2026-07-09-copilot-review-merge-gate-plan.md` (`9749EC1C`) with links to the existing repository artifacts (`decisions/2026-10-08-copilot-review-body-findings-gate-deliberation.md`, `plans/2026-10-08-copilot-review-body-findings-gate-plan.md`, `decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md`, and `plans/2026-10-30-copilot-review-gate-and-recorder-hardening-plan.md`).
    * Consumes and archives `712B7D3C`, `587D82C1`, `1211C319`, and `9749EC1C` in Step 5.6!

---

## 4. Decomposition & Task Summary (`235-F` / `242-S`)

| Unit | Task ID | Title | File Budget (`<= 3` files) | Surface Label | Size / Complexity |
|---|---|---|---|---|---|
| `U1` | `235.001-T` | Canonical Managed-Text Classification & Write-Boundary Producer Contract (`EF9402A4` `R12`) | `internal/ops/atomicwrite.go`, `internal/ops/atomicwrite_test.go` (2 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U2` | `235.002-T` | Fast Non-Mutating Line-Ending Preflight with Path Classification & `elapsed_ms` (`EF9402A4` `R11`/`R14`) | `internal/gates/line_endings.go`, `internal/gates/line_endings_test.go`, `internal/cli/cli.go` (3 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U3` | `235.003-T` | Owned Execution State & Baseline Partitioning (`15` Tracked + `59` Untracked & `211.015-T` Counterexample) (`EF9402A4` `R5`) | `internal/gates/leaf_diff.go`, `internal/gates/leaf_diff_test.go`, `internal/gates/worktree.go` (3 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U4` | `235.004-T` | Cross-Platform No-Follow Single-Link File Handle Primitives (`InspectRegularSingleLinkFile` & `ReadContainedReviewFile`) (`08ED26C7`, `DDB1E557`) | `internal/ops/reviewlock_windows.go`, `internal/ops/reviewlock_unix.go`, `internal/ops/containment_test.go` (3 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U5` | `235.005-T` | Gate Force-Audit Writer Hard-Link Leaf Refusal (`nlink > 1`) (`08ED26C7`) | `internal/gates/force_audit.go`, `internal/gates/force_audit_test.go` (2 files) | `harness-surface:harness-architect` | `S` / `low` |
| `U6` | `235.006-T` | Handle-Bound Single-Link Review Manifest & Recorder Reads + `R12` Producer Wiring (`DDB1E557`, `EF9402A4` `R12`) | `internal/ops/reviewrecord.go`, `internal/ops/reviewvalidate.go`, `internal/ops/reviewrecord_test.go` (3 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U7` | `235.007-T` | Handle-Bound `artifact_body_file` & `readBounded` Single-Link Verification (`DDB1E557`) | `internal/ops/reviewops.go`, `internal/ops/reviewconsumers.go`, `internal/ops/reviewops_test.go` (3 files) | `harness-surface:harness-architect` | `S` / `low` |
| `U8` | `235.008-T` | Checkpoint Pre-Resolve Handle-Bound Digest Guard & Case (b) `baseRef` Validation (`D0D3CA90`, `3097EAF1`) | `internal/checkpoint/finalize.go`, `internal/checkpoint/finalize_test.go` (2 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U9` | `235.009-T` | `copilot-review` Same-HEAD State Freshness & Post-Pagination Re-Verification (`712B7D3C`, `587D82C1`) | `internal/gates/copilot_review.go`, `internal/gates/copilot_review_test.go` (2 files) | `harness-surface:harness-architect` | `S` / `medium` |
| `U10` | `235.010-T` | Reconcile `docs/copilot-review-gate.md` Effective-Permission Disposition, Bypass Audit, Trust Boundary & Links (`1211C319`, `712B7D3C`, `587D82C1`, `9749EC1C`) | `docs/copilot-review-gate.md` (1 file) | `harness-surface:none` | `S` / `low` |
