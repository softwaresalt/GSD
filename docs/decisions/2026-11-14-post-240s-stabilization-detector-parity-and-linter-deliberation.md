---
title: "Wave 1 (Option 1) Deliberation: Post-240-S Stabilization, Detector External-Bundle Parity, Observation-Set/Gitlink/MCP Hardening, and Standard golangci-lint Restoration"
description: "Stage deliberation synthesizing the 28 Wave 1 (Option 1) deferred scope expansions from 240-S, 238-S, and 232-S into Feature 234-F (Shipment 241-S), recording P-021 C5/C6 unconditional duplicate scans and late-identifier reconciliations, and establishing the 20-task width-isolated (<=3 files/task) implementation architecture."
topic: "How should gsd stage the 28 Wave 1 (Option 1) post-240-S stabilization, external-bundle detector/verifier parity, cascade-close observation-set invariance, docs-only recursive gitlink fingerprinting, MCP mock-server process tree cleanup, and standard golangci-lint restoration items into Feature 234-F / Shipment 241-S?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-14"
source_stash:
  - "D83C5802"
  - "029F34A8"
  - "D5542BBC"
  - "04FE1006"
  - "89D1C522"
  - "8D23AC6E"
  - "52675F9F"
  - "1F226B5F"
  - "46D31390"
  - "57C7F521"
  - "D79171F2"
  - "7BF118CB"
  - "D65CAF5A"
  - "238B4BF7"
  - "01DBE1FC"
  - "7E378794"
  - "146EDEC1"
  - "AF567407"
  - "E70B8A56"
  - "6D11371E"
  - "9324B593"
  - "1415953F"
  - "06940D0C"
  - "69FCE80E"
  - "79C5F5D9"
  - "9F67B89B"
  - "89B18D97"
  - "2CA11B2F"
linked_artifacts:
  - "docs/plans/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan.md"
  - "docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md"
  - "docs/closure/240-S-233-F-post-merge-closure.md"
  - "docs/closure/238-S-231-F-post-merge-closure.md"
  - "docs/closure/232-S-225-F-post-merge-closure.md"
tags:
  - "par-01"
  - "verifyworkspace"
  - "escalation-chain"
  - "cascade-close"
  - "docsonlycheck"
  - "golangci-lint"
  - "p-021"
---

# Wave 1 (Option 1) Deliberation: Post-`240-S` Stabilization, Detector External-Bundle Parity, and Standard `golangci-lint` Restoration (`234-F` / `241-S`)

## 1. Context & Problem Frame

With Shipment `240-S` (`233-F`) merged (`3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, PR #95) and closed (`archived_status: shipped`), the next cohesive release unit (**Wave 1 / Option 1**) consolidates **28 deferred scope expansions** captured across `240-S` (9 entries), `238-S` (5 entries), and `232-S` (14 pinpointed lint entries paired with `238B4BF7`) into **Feature `234-F` / Shipment `241-S`** (with a `blocks` dependency on `240-S`):

1. **Cluster 1 — Detector & Verifier External-Bundle Parity (`D83C5802`, `029F34A8`, `D5542BBC`)**:
   - `PAR-01` (`internal/detectors/par/par01.go`) currently verifies `.gsd/harness-manifest.yaml` `*.tmpl` sources and `.gsd/backlog-registry.yaml` template parity only when `templates/` exists as a workspace-contained directory (`hasTemplatesDir`), skipping source-template checks in ordinary consumer workspaces backed by `GSD_HOME` or `.gsd/gsd-assets*.zip`.
   - `CheckEscalationChainDirectiveParity` (`internal/verifyworkspace/verify.go`) currently runs in `VerifyWorkspaceMap` only when `install_mode == "self-install"` or `hasAllEscalationParityPairs(wsAbs)` holds, skipping ordinary consumer installations where the 4 installed mirrors live in `wsAbs` (`.github/...`) and the 4 `.tmpl` templates live in `homeAbs` or `homeBundle`.
   - Low-severity polish (`D5542BBC`) covers `collectDeclaredModelFamilies` in `internal/modelrouting/resolver.go` (`TierFallbackDict` + catalog/chain/orchestrator default family coverage), partial `DefaultRegistry` union in `PAR-01` `checkMCPParity`, and documenting `gsd gate pre-review --base <ref> [--json]` in `Usage` and `GateUsage` (`internal/cli/cli.go`).
2. **Cluster 2 — `1.4.0` Config Template Rendering Slots & Manifest/Plan Metadata Drift (`04FE1006`, `89D1C522`)**:
   - `templates/harness-config.yaml.tmpl` currently hardcodes `schema_version: "1.3.0"` and emits direct `stage.escalation` / `ship.escalation` keys without `1.4.0` slots for `escalation.chain`, `unavailable_routes`, and `unavailable_families`.
   - `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md` carried pre-existing frontmatter drift (`status: "draft"`, `artifact_version: 1`, `plan_review_cycles: 1` vs. Attempt 2 `PASS` at revision 4) — which Stage reconciles directly during `241-S` staging (`chore/stage-241-S`) because `_Ship`'s role boundary forbids planning-artifact edits — while `.gsd/harness-manifest.yaml` `config_hash` / `.gsd/config.yaml` checksum are reconciled in `U4` (`234.004-T`) with the settled `.gsd/config.yaml` LF-normalized SHA-256 digest.
3. **Cluster 3 — Documentation & Template Alignment (`8D23AC6E`, `52675F9F`, `1F226B5F`, `46D31390`, `57C7F521`)**:
   - `docs/gates-reference.md` (`8D23AC6E`) needs synchronization with `internal/cli/cli.go` `runGatePreReview` and all four registered built-in detectors (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`).
   - `docs/design-docs/crash-resumption-prune-on-restore-protocol.md` and `templates/agents/_orchestrator.agent.md.tmpl` + `.github/agents/_orchestrator.agent.md` (`52675F9F`) need alignment with the `70C6BECC` graceful `agent-engram` restore degradation contract over `backlogit` `state_dump` and `docs/memory/`.
   - `.github/skills/install-harness/SKILL.md` (`1F226B5F`) contains inline `BEGIN`/`END` HTML comment markers for `capability-pack-deferral` on lines 905–906 outside a fenced code block, causing `ART-01` to emit 2 findings.
   - `docs/tuning-guide.md`, `.github/skills/install-harness/SKILL.md`, `.github/skills/tune-harness/SKILL.md`, and `_orchestrator.agent.md` (`46D31390`) retain Python-era references (`internal/frontmatter_contract.py`, `internal/startup_script_contract.py`, `verify_workspace.py`, `_compose_site_route_variables`, duplicate `Agent, tier-routed` row) and omit `targeted_checks.escalation_chain_directive_parity` / `targeted_checks.model_routing_escalation`.
   - `templates/instructions/technology-go.instructions.md.tmpl` and `.github/instructions/go.instructions.md` (`57C7F521`) need Go 1.23+ qualification on `range-over-func` iterators under the Go 1.22+ target bullet.
4. **Cluster 4 — Cascade-Close Observation Invariance, Docs-Only Gitlink Hardening & MCP Test Cleanup (`D79171F2`, `7BF118CB`, `D65CAF5A`)**:
   - `D79171F2`: `internal/shipmentclose/workflow.go` captures `pre_close.observation_set` (`captureProtectedObservationSnapshots`), including non-manifest parents and siblings, but `executeSupervisedClose` and `RecoverCascadeClose` only check `OutOfManifestDescendantIDs` and `DeliberationIDs` after `backlogit shipment ship` — never verifying post-close invariance of the full `pre_close.observation_set`.
   - `7BF118CB`: `GitlinkWorktreeFingerprint` (`internal/docsonlycheck/docsonlycheck.go`) passes `--ignore-submodules=none` to `git status` at the top-level submodule, which does not recursively override `submodule.<name>.ignore=all` or detect newly ignored untracked files inside deeper nested submodules (`module/nested/deep`).
   - `D65CAF5A`: `TestMCPStdioConformanceRunnerWithMockServer` (`internal/cli/kbdb_direct_mcp_test.go`) can intermittently report false-positive orphaned descendants under whole-suite parallel `go test ./...` load on Windows because `sampleDescendants()` was called after `cmd.Wait()` closed `childPID`'s OS handle (allowing Windows PID reuse), `trackedDescendants` were checked without an exit-propagation poll, and `stderrEOF` used a 300ms drain wait.
5. **Cluster 5 — Standard `golangci-lint` Suite Restoration & Codebase Lint Cleanup (`238B4BF7` + 14 Pinpointed Lint Entries)**:
   - Restoring `linters.default: standard` (`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`) in `.golangci.yml` (`238B4BF7`) requires resolving all **39 standard-linter findings** across `cmd/` and `internal/` (**27 `errcheck`**, **8 `staticcheck`**, **3 `unused`**, **1 `ineffassign`**), including the 14 pinpointed `232-S` entries (`01DBE1FC`, `7E378794`, `146EDEC1`, `AF567407`, `E70B8A56`, `6D11371E`, `9324B593`, `1415953F`, `06940D0C`, `69FCE80E`, `79C5F5D9`, `9F67B89B`, `89B18D97`, `2CA11B2F`) and the remaining 25 package findings across `internal/ops`, `internal/checkpoint`, `internal/gitops`, and `internal/gates`.

---

## 2. P-021 C5/C6 Triage: Unconditional Duplicate Detection (A) & Late-Identifier Reconciliation (B)

Per `_stage.agent.md` Step 1 (`Deferred-Expansion Triage Obligations`, P-021 C5/C6), Stage executed:
- **(A) Unconditional duplicate detection** across all 366 active stash entries in `.backlogit/stash.jsonl` and all archived stash entries in `.backlogit/archive/stash.jsonl` for all 28 scoped IDs (including explicit inspection of `DISCOVERY-STATUS: AMBIGUOUS candidates 8F30C7A9, A20B041A` on `238B4BF7` and `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` on `57C7F521`, `D79171F2`, `7BF118CB`, and `D65CAF5A`).
- **(B) Mandatory late-identifier reconciliation** over all 25 entries carrying `PR=N/A` / `PR N/A`, updating each entry in place via `backlogit stash edit <id> --text ... --jsonrpc` from the Ship-owned residual-risk records (`docs/closure/240-S-233-F-post-merge-closure.md`, `docs/closure/runtime-verification-240-s-2026-11-14.md`, `docs/closure/238-S-231-F-post-merge-closure.md`, `docs/closure/runtime-verification-238-s-2026-11-11.md`, and `docs/closure/232-S-225-F-post-merge-closure.md`).

| Stash ID | Originating Shipment / Task | Duplicate Scan Outcome (A) | Late-Identifier Reconciliation Outcome (B) | Target Task(s) in `234-F` |
|---|---|---|---|---|
| `D83C5802` | `240-S` / `233.001-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Already populated at capture (`PR=#95; review-thread=PRRT_kwDOVWDC_s63aZCA`); no-op (idempotent) | `234.001-T` |
| `029F34A8` | `240-S` / `233.006-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Already populated at capture (`PR=#95; review-thread=PRRT_kwDOVWDC_s63aZCL`); no-op (idempotent) | `234.002-T` |
| `D5542BBC` | `240-S` / `233.001-T`, `233.003-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49` from `docs/closure/240-S-233-F-post-merge-closure.md`; `review-thread=N/A` stands as truthful terminal record | `234.001-T`, `234.003-T` |
| `04FE1006` | `240-S` / `233.007-T` | Clean duplicate scan (`0` duplicates; verified historical `477D37BD` is a distinct 1.3.0 `LEGACY_ESCALATION_*` prose/comment item) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49`; `review-thread=N/A` stands | `234.002-T`, `234.004-T`, `234.007-T` |
| `89D1C522` | `240-S` / `233.008-T`..`233.010-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49`; `review-thread=N/A` stands; historical `240-S` plan frontmatter reconciled directly by Stage on `chore/stage-241-S` | `234.004-T` |
| `8D23AC6E` | `240-S` / `233.003-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49`; `review-thread=N/A` stands | `234.005-T` |
| `52675F9F` | `240-S` / `233.008-T`..`233.010-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49`; `review-thread=N/A` stands | `234.006-T`, `234.008-T` |
| `1F226B5F` | `240-S` / `233.007-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49`; `review-thread=N/A` stands | `234.007-T` |
| `46D31390` | `240-S` / `233.006-T`, `233.007-T` | Clean duplicate scan (`0` duplicates in active or archived stash) | Reconciled in place via `backlogit stash edit`: recovered `PR=#95`, `merge_commit_sha=3abfa85a7a221c4cc5e351152dd144ed8b1adbca`, `head=af902fa5dff6763011e51b855c08264a2b298c49`; `review-thread=N/A` stands | `234.006-T`, `234.007-T`, `234.008-T` |
| `57C7F521` | `238-S` / `231.003-T` | Clean duplicate scan (`0` duplicates; `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` resolved clean) | Reconciled in place via `backlogit stash edit`: recovered `PR #89`, `merge_commit_sha=014b78734338dca7e1ecb2186255467485e44c11`, `head=35a63c8de4efff1e373446e7e39e2f7c119b8f59` from `docs/closure/238-S-231-F-post-merge-closure.md`; `review-thread=N/A` stands | `234.005-T` |
| `D79171F2` | `238-S` / `231.003-T` | Clean duplicate scan (`0` duplicates; `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` resolved clean) | Reconciled in place via `backlogit stash edit`: recovered `PR #89`, `merge_commit_sha=014b78734338dca7e1ecb2186255467485e44c11`, `head=35a63c8de4efff1e373446e7e39e2f7c119b8f59`; `review-thread=N/A` stands | `234.009-T` |
| `7BF118CB` | `238-S` / `231.010-T` | Clean duplicate scan (`0` duplicates; `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` resolved clean) | Reconciled in place via `backlogit stash edit`: recovered `PR #89`, `merge_commit_sha=014b78734338dca7e1ecb2186255467485e44c11`, `head=35a63c8de4efff1e373446e7e39e2f7c119b8f59`; `review-thread=N/A` stands | `234.010-T` |
| `D65CAF5A` | `238-S` / `231.009-T` | Clean duplicate scan (`0` duplicates; `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` resolved clean) | Reconciled in place via `backlogit stash edit`: recovered `PR #89`, `merge_commit_sha=014b78734338dca7e1ecb2186255467485e44c11`, `head=35a63c8de4efff1e373446e7e39e2f7c119b8f59`; `review-thread=N/A` stands | `234.020-T` |
| `238B4BF7` | `238-S` / `231.008-T` | Evaluated `DISCOVERY-STATUS: AMBIGUOUS candidates 8F30C7A9, A20B041A`: verified in `.backlogit/archive/stash.jsonl` that `A20B041A` and `8F30C7A9` were archived in `238-S` after creating `.golangci.yml` with `linters.default: none` + `govet` for Go 1.27 export-data v5 compatibility; `238B4BF7` is the distinct surviving entry to restore `linters.default: standard` and fix the 39 standard-linter issues (`0` active duplicates) | Already populated at capture (`PR #89; review thread PRRT_kwDOVWDC_s63L2hM`); no-op (idempotent) | `234.002-T`, `234.011-T`..`234.020-T` |
| `01DBE1FC` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/cli/cli.go` `readBoundedPath` `f.Close`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c` from `docs/closure/232-S-225-F-post-merge-closure.md`; `review-thread=N/A` stands | `234.003-T` |
| `7E378794` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/docsonlycheck/docsonlycheck.go` `os.Remove`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.010-T` |
| `146EDEC1` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/ops/boundedreader.go:79` `f.Close`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.012-T` |
| `AF567407` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/ops/exec_test.go:54` `os.Stdout.WriteString`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.012-T` |
| `E70B8A56` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/ops/reviewlock_windows_test.go:84` `syscall.CloseHandle`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.011-T` |
| `6D11371E` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/ops/reviewrecord_test.go` `os.Remove`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.011-T` |
| `9324B593` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/verifyworkspace/verify.go` `f.Close`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.002-T` |
| `1415953F` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/harnesssurfaces/verdict_test.go:36` `ineffassign`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.017-T` |
| `06940D0C` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/gates/carryforward.go:267` `QF1001`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.018-T` |
| `69FCE80E` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/gates/closure_contract.go:1043` `S1007`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.018-T` |
| `79C5F5D9` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/ops/registry_test.go:253` `SA4000`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.013-T` |
| `9F67B89B` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/verifyworkspace/prepush_render_test.go:236` `QF1001`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.002-T` |
| `89B18D97` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/verifyworkspace/review_pattern_learning_contract_test.go:180` `QF1001`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.020-T` |
| `2CA11B2F` | `232-S` / `225.001-T` | Pinpointed per-file sub-item (`internal/gates/gates_test.go` `unused` helper `human`) under `238B4BF7` (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#69`, `merge_commit_sha=71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e`, `head=585c15120300c51cf48887b546541e48f5223c1c`; `review-thread=N/A` stands | `234.019-T` |

---

## 3. Technical Design Decisions

### D1: `PAR-01` External `GSDHome` & Runtime Bundle Resolution (`D83C5802`, `D5542BBC`)

- **Problem**: `checkManifestParity` and `checkBacklogRegistryParity` in `internal/detectors/par/par01.go` currently check for `templates/` only inside `ctx.WorkspaceRoot`. In ordinary consumer workspaces where `templates/` is not unpacked into the target repo, `PAR-01` silently skips template-existence and backlog-registry template comparison. Additionally, `checkMCPParity` only falls back to `canonicalMCPTools` when `len(expected) == 0`, so if a test binary links `internal/checkpoint` (`checkpoint_scan` registered) without linking `internal/verifyworkspace` or `internal/cli` (`review_record-result` / `review_recover-recording` registered), `ProjectionAllowlist()` returns `["checkpoint_scan"]` (length 1) and falsely reports `review_record-result` and `review_recover-recording` in `.mcp.json` as unprojected.
- **Decision**:
  1. Add a helper `par01ResolveTemplateRoot` / `openExternalTemplateSource(ctx detectors.DetectorContext)` in `internal/detectors/par/par01.go` that resolves external template sources when `templates/` is absent from `ctx.WorkspaceRoot` using the canonical precedence:
     - `ctx.DetectorMetadata["gsd_home"]` (non-empty string, if supplied),
     - `os.Getenv("GSD_HOME")` (when set),
     - `<ctx.WorkspaceRoot>/.gsd` via `bundle.ResolveArchiveForVersion(filepath.Join(root, ".gsd"), version.Version)` **only** (never falling back to `bundle.ResolveArchiveInDir(filepath.Join(root, ".gsd"))` when `ResolveArchiveForVersion` returns an error, because `ResolveArchiveForVersion` already falls back to legacy `gsd-assets.zip`/`gsd.zip` when no mismatched versioned archive exists; when `ResolveArchiveForVersion` returns an error such as `ErrBundleVersionMismatch` or `ErrRuntimeManifestInvalid`, `PAR-01` preserves that resolution error and emits a `high`-severity `PAR-01` finding rather than silently accepting an incompatible bundle or skipping template validation) and `bundle.Open(...)`,
     - `version.Home()` when it resolves to a valid bundle or directory containing `templates/`.
  2. In `checkManifestParity(ctx)` and `checkBacklogRegistryParity(ctx)`:
     - When `templates/` exists as a contained directory under `ctx.WorkspaceRoot`, preserve existing contained filesystem resolution (`ops.ResolveContainedPath`).
     - Otherwise, when `openExternalTemplateSource(ctx)` returns a resolution error, emit a `high`-severity `PAR-01` finding; when it returns a `*bundle.Bundle` (closed via `defer func() { _ = b.Close() }()`), validate `tmplSub := strings.TrimPrefix(filepath.ToSlash(tmpl), "templates/")` (rejecting empty, absolute, backslash, or `..` traversal paths as a `PAR-01` finding) and check `b.Exists("templates/" + tmplSub)` when `b.IsZip()` (or `ops.ResolveContainedPath(b.SourcePath(), filepath.Join("templates", filepath.FromSlash(tmplSub)))` when `!b.IsZip()`) for manifest `*.tmpl` entries and `b.ReadFile("templates/backlog/registries/" + toolName + ".registry.yaml")` for backlog registry parity, backed by a mismatched-version bundle regression subtest in `TestPAR01ResolvesTemplatesFromExternalGSDHomeBundle` / `TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity` proving `PAR-01` rejects `.gsd/gsd-assets-v0.0.1.zip` when it mismatches `version.Version`.
  3. In `checkMCPParity(root)`: read projected tools via package-private seam `projectionAllowlistFunc()` (defaulting to `ops.DefaultRegistry().ProjectionAllowlist()`) and compute `expected` as the sorted, deduplicated union of `projectionAllowlistFunc()` and `canonicalMCPTools` (`"checkpoint_scan"`, `"review_record-result"`, `"review_recover-recording"`) so partial `init()` registration in isolated test binaries never produces false-positive unprojected-tool findings while any extra projected operation registered in `ops.DefaultRegistry()` is still enforced.

### D2: Ordinary-Consumer `CheckEscalationChainDirectiveParity` & `1.4.0` Config Template Rendering (`029F34A8`, `04FE1006`, `89D1C522`, `9324B593`)

- **Problem**:
  1. `CheckEscalationChainDirectiveParity(home string)` in `internal/verifyworkspace/verify.go` assumes both `templates/...` and `.github/...` reside under the same `home` directory, and `VerifyWorkspaceMap` gates the check on `installMode == "self-install" || hasAllEscalationParityPairs(wsAbs)`. Ordinary consumer installations have `.github/...` mirrors in `wsAbs` and `.tmpl` templates in `homeAbs` / `homeBundle`, so `VerifyWorkspaceMap` skips `escalation_chain_directive_parity` for ordinary consumers.
  2. `templates/harness-config.yaml.tmpl` hardcodes `schema_version: "1.3.0"` and emits direct `stage.escalation` / `ship.escalation` keys without `1.4.0` slots for `escalation.chain`, `unavailable_routes`, and `unavailable_families`.
- **Decision**:
  1. Add `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs string, homeBundle *bundle.Bundle) []string` in `internal/verifyworkspace/verify.go` (keeping `CheckEscalationChainDirectiveParity(home string)` as a wrapper calling `CheckEscalationChainDirectiveParityForWorkspace(home, home, nil)`):
     - Reads `.gsd/harness-manifest.yaml` and the 4 installed mirrors (`.github/instructions/escalation-protocol.instructions.md`, `.github/agents/_stage.agent.md`, `.github/agents/_ship.agent.md`, `.github/policies/workflow-policies.md`) from `wsAbs` via `ops.ResolveContainedPath(wsAbs, mirrorRel)`.
     - Reads the 4 source `.tmpl` files from `wsAbs` when `templates/` exists in `wsAbs`, else from `homeBundle.ReadFile(tmplRel)` when `homeBundle != nil && homeBundle.IsZip()`, else from `ops.ResolveContainedPath(homeAbs, tmplRel)`.
     - In `VerifyWorkspaceMap`, invoke `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, homeBundle)` whenever `installMode == "self-install"`, `hasAllEscalationParityPairs(wsAbs)`, or `hasInstalledEscalationMirrors(wsAbs, manifest)` (all 4 escalation mirrors exist in `wsAbs` or are listed in `manifest["artifacts"]` and a template source `wsAbs/templates`, `homeAbs/templates`, or `homeBundle` is available).
  2. In `deriveRouteFamilyVariables` / `deriveTemplateVariables` (`internal/verifyworkspace/verify.go`) and `templates/harness-config.yaml.tmpl`:
     - Populate `CONFIG_SCHEMA_VERSION` (`strOr(config["schema_version"], "1.3.0")`).
     - Populate `UNAVAILABLE_ROUTES_YAML` and `UNAVAILABLE_FAMILIES_YAML`: when `config["schema_version"] == "1.4.0"` (or the respective list is non-empty in `mr`), format as `yamlFlowList(list)` when non-empty (else `""` so `{{OMIT_IF_UNCONFIGURED}}` drops the line completely).
     - For each escalation role (`stage`, `ship`), when `<role>.escalation.chain` is declared (`modelrouting.EscalationBlockHasChain(nested)`):
       * Set `<ROLE>_ESCALATION_CHAIN_YAML` to the deterministic inline JSON/YAML representation of `nested["chain"]` (e.g., `[{"route":"architect"},...]`),
       * Force `<ROLE>_ESCALATION_FAMILY`, `<ROLE>_ESCALATION_PROVIDER`, `<ROLE>_ESCALATION_REASONING_EFFORT`, and `<ROLE>_ESCALATION_CONTEXT_TIER` to `""`, and set `<ROLE>_ESCALATION_DIRECT_PREFIX` to `"# "` so the 4 direct keys in `templates/harness-config.yaml.tmpl` render as YAML comments (`# model_family: ""`) and never coexist as YAML keys alongside `chain:`.
       * When `<role>.escalation.chain` is NOT declared, set `<ROLE>_ESCALATION_CHAIN_YAML` to `""` (dropped by `{{OMIT_IF_UNCONFIGURED}}`) and `<ROLE>_ESCALATION_DIRECT_PREFIX` to `""` so chain-free `1.3.0` and `1.4.0` configs render byte-identically to existing behavior.
  3. Reconcile `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md` frontmatter (`status: "approved"`, `artifact_version: 4`, `plan_review_cycles: 2`) directly during `241-S` staging (`chore/stage-241-S`) so Ship never modifies a planning artifact, and refresh `.gsd/harness-manifest.yaml` `config_hash` and `.gsd/config.yaml` checksum in `U4` (`234.004-T`, 2-file budget: `templates/harness-config.yaml.tmpl` and `.gsd/harness-manifest.yaml`) to the settled LF-normalized SHA-256 of `.gsd/config.yaml` (`89D1C522`).

### D3: Cascade-Close Protected `observation_set` Baseline Invariance (`D79171F2`)

- **Problem**: `RunCascadeClose` (`internal/shipmentclose/workflow.go:759`) captures `protectedSnaps` (`pre_close.observation_set`), which includes non-manifest parent features (`parents`), sibling tasks under those parent features, `OutOfManifestDescendantIDs`, and unverified linked deliberations. However, `executeSupervisedClose` and `RecoverCascadeClose` do not compare post-close snapshots of `pre_close.observation_set` against the captured baseline.
- **Decision**:
  - Add `verifyObservationSetInvariance(storageRoot string, preCloseRecord any) ([]gates.MemberEvidenceSnapshot, []string)` in `internal/shipmentclose/workflow.go` that decodes `pre_close.observation_set` (supporting both in-memory `[]map[string]any` and JSON-decoded `[]any`), captures post-close snapshots via `gates.CaptureMemberSnapshots(storageRoot, ids)`, and compares each item's `Location`, `SHA256`, `Status`, and `ArchivedStatus` against the baseline snapshot.
  - Wire `verifyObservationSetInvariance` into both `executeSupervisedClose` and `RecoverCascadeClose`: if any `observation_set` item was mutated, moved (`queue` <-> `archive`), or deleted, append deterministic diagnostics (`Protected observation-set artifact '<id>' mutated during cascade close: ...`) to `bundle.MemberMutationsDetected` (and `post_close.observation_set_mutations`), set `bundle.Passed = false`, reuse the existing canonical diagnosis code `"POSTCONDITION_MEMBER_MUTATED"` from `gates.CascadeFailureDiagnosisCodes` (`internal/gates/cascade_evidence.go`) when `bundle.FailureDiagnosisCode == "NONE"` or `""` (without adding a new code to the closed diagnosis set), set `postVerdict = "fail"`, and fail closed with `ExitPostconditionFailed` (exit `4`) and `mutation_state: "indeterminate"`.

### D4: Recursive Submodule Gitlink Fingerprinting in `docs-only-check` (`7BF118CB`, `7E378794`)

- **Problem**: `GitlinkWorktreeFingerprint(repoRoot, relPath)` in `internal/docsonlycheck/docsonlycheck.go` runs `git status --porcelain=v1 -z --untracked-files=all --no-renames --ignore-submodules=none` only at the top-level submodule directory. When a submodule contains nested submodules (`module/nested/deep`) configured with `submodule.<name>.ignore = all` in the nested `.gitmodules`, or untracked files hidden by newly added ignore rules inside the submodule, top-level `git status` does not expose the nested dirt.
- **Decision**:
  - Factor `gitlinkWorktreeFingerprintDepth(repoRoot, relPath string, depth int) (string, bool)` (bounded by `maxSubmoduleDepth = 8`):
    1. Validate `relPath`, containment (`!linkInPath(repoRoot, relPath)`), `rev-parse --show-toplevel`, `status --porcelain=v1 -z --untracked-files=all --no-renames --ignore-submodules=none`, and `newlyIgnoredPaths(submodule)` (must be empty and error-free).
    2. Inspect `indexEntries(submodule)`: for every nested `160000 <expectedSHA>` entry at `childRel`, recursively call `gitlinkWorktreeFingerprintDepth(submodule, childRel, depth+1)` and require `ok && childFP == "160000 "+expectedSHA`.
  - Also wrap `defer os.Remove(baseFile)` at line 1299 of `internal/docsonlycheck/docsonlycheck.go` as `defer func() { _ = os.Remove(baseFile) }()` (`7E378794`).

### D5: Mock MCP Server Process-Tree Cleanup & `internal/ops` Handle/Probe Cleanup (`D65CAF5A`, `E70B8A56`, `6D11371E`)

- **Problem**: During full-suite `go test ./...` runs on Windows, `TestMCPStdioConformanceRunnerWithMockServer` (`internal/cli/kbdb_direct_mcp_test.go`) intermittently failed in `Tier A sequential cycle 2` with `orphaned descendant process remained alive after server exit`, `internal/ops/reviewlock_windows_test.go:84` (`E70B8A56`) has an unchecked `defer syscall.CloseHandle(h)`, `internal/ops/reviewlock_windows.go:133,150` (`238B4BF7` items 26–27) has two unchecked `defer syscall.CloseHandle(...)` calls in `IsProcessAlive` and `FindDescendantPIDs` (whereas `acquireOSLockFile` already handles `_ = syscall.CloseHandle(h)`), and `internal/ops/reviewrecord_test.go:1274` (`6D11371E`) has an unchecked `defer os.Remove(probe)`. Static root-cause analysis identified two compounding causes in `internal/cli/kbdb_direct_mcp_test.go`:
  1. `runSingleKBDBSession` in `internal/cli/kbdb_direct_mcp_test.go` called `sampleDescendants()` *after* `<-waitCh` (`cmd.Wait()`), when `cmd.Wait()` had already closed `childPID`'s OS handle and allowed Windows PID reuse, and used a 300ms timeout on `<-stderrEOF` without polling `trackedDescendants` for exit propagation.
  2. The second sub-assertion in `TestMCPStdioConformanceRunnerWithMockServer` (`GSD_TEST_SPAWN_ORPHAN=1`) spawns a 2-second sleeper child (`GSD_TEST_MOCK_KBDB_ORPHAN_CHILD=1`); if `reap()` misses it before `orphan.Start()` registers in the snapshot, it can outlive the test.
- **Decision**:
  1. In `U11` (`234.011-T`, `labels: [harness-surface:harness-architect]`, 3 files: `internal/ops/reviewrecord.go`, `internal/ops/reviewrecord_test.go`, `internal/ops/reviewlock_windows_test.go`): convert `if fence == "" ... else if fence == mark` at `internal/ops/reviewrecord.go:480` to `switch fence` (`QF1003`) and export behavioral RED helper `UpsertReviewSectionFenced(body, heading, replacement string) string` delegating to `upsertReviewSection`; wrap `defer os.Remove(probe)` at `internal/ops/reviewrecord_test.go:1274` (`6D11371E`) in `defer func() { _ = os.Remove(probe) }()` and add cross-platform RED roster test `TestUpsertReviewSectionFenced` (`234.011-T:TestUpsertReviewSectionFenced`); and wrap `defer syscall.CloseHandle(h)` at `internal/ops/reviewlock_windows_test.go:84` (`E70B8A56`) in `defer func() { _ = syscall.CloseHandle(h) }()`, covered on Windows by behavioral unit test `TestAcquireAndReleaseOSLockFileClosesHandleCleanly` exercising `acquireOSLockFile`, `IsProcessAlive`, and `FindDescendantPIDs`.
  2. In `U14` (`234.014-T`, `labels: [harness-surface:harness-architect]`, 3 files: `internal/ops/lifecycle.go`, `internal/ops/reviewlock_windows.go`, `internal/ops/mcp_test.go`): wrap `defer syscall.CloseHandle(h)` in `IsProcessAlive` at `internal/ops/reviewlock_windows.go:133` and `defer syscall.CloseHandle(snap)` in `FindDescendantPIDs` at `internal/ops/reviewlock_windows.go:150` (`238B4BF7` `errcheck` items 26–27) in `defer func() { _ = syscall.CloseHandle(...) }()` alongside `internal/ops/lifecycle.go:164,173,179` (`RecordAndReadProcessLifecycleEvents` RED helper) and `internal/ops/mcp_test.go:246,312-314` (`TestOpsLifecycleEventAndProcessLivenessHandles`, marker `234.014-T:TestOpsLifecycleEventAndProcessLivenessHandles`), verified with `GOOS=windows go vet ./internal/ops/...` and `GOTOOLCHAIN=go1.27.0 golangci-lint run ./internal/ops/...`.
  3. In `U20` (`234.020-T`, `labels: [harness-surface:none]`, 3 files: `.golangci.yml`, `internal/verifyworkspace/review_pattern_learning_contract_test.go`, `internal/cli/kbdb_direct_mcp_test.go` — config + `_test.go` only, zero production `.go` files): in `internal/cli/kbdb_direct_mcp_test.go` (`D65CAF5A`), sample descendants *before* `cmd.Wait()` completes (removing the post-`Wait()` `sampleDescendants()` call), poll `trackedDescendants` for up to `250ms` after parent exit via `waitForMockProcessTreeExit` so children that are mid-exit with their parent finish cleanly before being declared orphans, increase the `stderrEOF` drain wait from `300ms` to `2s`, ensure deterministic descendant drain before `TestMCPStdioConformanceRunnerWithMockServer` returns, and add portable cross-platform unit test `TestWaitForMockProcessTreeExitDrainsDescendants`.

### D6: Complete 39-Finding Standard `golangci-lint` Remediation & `.golangci.yml` Restoration (`238B4BF7` + 14 Pinpointed Entries)

- **Exhaustive Static Inventory (39/39 findings accounted for)**:
  - **27 `errcheck` findings**:
    1. `internal/cli/cli.go:2673` (`defer f.Close()` in `readBoundedPath` — `01DBE1FC`, `U3`)
    2. `internal/docsonlycheck/docsonlycheck.go:1299` (`defer os.Remove(baseFile)` — `7E378794`, `U10`)
    3. `internal/ops/boundedreader.go:79` (`defer f.Close()` — `146EDEC1`, `U12`)
    4. `internal/ops/exec_test.go:54` (`os.Stdout.WriteString(a + "\n")` — `AF567407`, `U12`)
    5. `internal/ops/reviewlock_windows_test.go:84` (`defer syscall.CloseHandle(h)` — `E70B8A56`, `U11`)
    6. `internal/ops/reviewrecord_test.go:1274` (`defer os.Remove(probe)` — `6D11371E`, `U11`)
    7. `internal/verifyworkspace/verify.go:1080` (`defer root.Close()` — `9324B593`, `U2`)
    8. `internal/verifyworkspace/verify.go:1095` (`defer f.Close()` — `9324B593`, `U2`)
    9. `internal/verifyworkspace/verify.go:1666` (`defer homeBundle.Close()` — `9324B593`, `U2`)
    10. `internal/ops/exec.go:292` (`defer f.Close()`, `U12`)
    11. `internal/ops/caswrite.go:71` (`defer f.Close()`, `U13`)
    12. `internal/ops/lifecycle.go:164` (`defer wsRoot.Close()`, `U14`)
    13. `internal/ops/lifecycle.go:173` (`defer gsdRoot.Close()`, `U14`)
    14. `internal/ops/lifecycle.go:179` (`defer rtRoot.Close()`, `U14`)
    15. `internal/ops/mcp_test.go:246` (`defer pw.Close()`, `U14`)
    16. `internal/ops/mcp_test.go:312` (`defer prIn3.Close()`, `U14`)
    17. `internal/ops/mcp_test.go:313` (`defer pwIn3.Close()`, `U14`)
    18. `internal/ops/mcp_test.go:314` (`defer prOut3.Close()`, `U14`)
    19. `internal/checkpoint/create.go:229` (`defer f.Close()`, `U15`)
    20. `internal/checkpoint/inventory.go:190` (`defer f.Close()`, `U15`)
    21. `internal/checkpoint/scan.go:79` (`defer f.Close()`, `U16`)
    22. `internal/gitops/sync_main.go:82` (`defer os.RemoveAll(dir)`, `U17`)
    23. `internal/gates/engine_registry.go:426` (`defer root.Close()`, `U19`)
    24. `internal/gates/engine_registry.go:431` (`defer dir.Close()`, `U19`)
    25. `internal/gates/engine_registry.go:445` (`defer f.Close()`, `U19`)
    26. `internal/ops/reviewlock_windows.go:133` (`defer syscall.CloseHandle(h)` in `IsProcessAlive` — `U14`)
    27. `internal/ops/reviewlock_windows.go:150` (`defer syscall.CloseHandle(snap)` in `FindDescendantPIDs` — `U14`)
  - **8 `staticcheck` findings**:
    1. `internal/gates/carryforward.go:267` (`QF1001` — `06940D0C`, `U18`)
    2. `internal/gates/closure_contract.go:1043` (`S1007` — `69FCE80E`, `U18`)
    3. `internal/ops/registry_test.go:253` (`SA4000` — `79C5F5D9`, `U13`)
    4. `internal/verifyworkspace/prepush_render_test.go:236` (`QF1001` — `9F67B89B`, `U2`)
    5. `internal/verifyworkspace/review_pattern_learning_contract_test.go:180` (`QF1001` — `89B18D97`, `U20`)
    6. `internal/ops/containment.go:214` (`QF1001`, `U13`)
    7. `internal/checkpoint/finalize.go:343` (`QF1001` — `U16` / `234.016-T` implements `isArchivedShipmentStatusValid(status, archivedStatus string) bool` with the positive validity predicate `return status == "shipped" || (status == "archived" && archivedStatus == "shipped")` — accepting `("shipped", "")`, `("shipped", "shipped")`, and `("archived", "shipped")`, and rejecting `("archived", "done")`, `("archived", "abandoned")`, and `("queued", "")` — and wires the production guard at `internal/checkpoint/finalize.go:343` (`statusVal`, `archivedStatusVal`) to replace `if statusVal != "shipped" && !(statusVal == "archived" && archivedStatusVal == "shipped")` with `if !isArchivedShipmentStatusValid(statusVal, archivedStatusVal)`, eliminating `!(...)` and satisfying `QF1001` while preserving exact boolean semantics so the production finalization path delegates directly to `isArchivedShipmentStatusValid`)
    8. `internal/ops/reviewrecord.go:480` (`QF1003` tagged `switch fence` in `upsertReviewSection`, `U11`, plus proactive `switch resolved.Kind` cleanup in `internal/gates/engine_registry.go:505`, `U19`)
  - **3 `unused` findings**:
    1. `internal/gates/gates_test.go:1110` (`human` — `2CA11B2F`, `U19`)
    2. `internal/gates/worktree.go:738` (`foreignDigestMutated`, `U19`)
    3. `internal/gates/worktree.go:933` (`sortedForeignPaths`, `U19`)
  - **1 `ineffassign` finding**:
    1. `internal/harnesssurfaces/verdict_test.go:35` (`task` — `1415953F`, `U17`)
- **P-004 Surface Alignment (`14` `harness-surface:harness-architect` + `6` `harness-surface:none`) & Behavioral Regression Coverage**:
  Per `_stage.agent.md` Step 4 item 3 (`P-004 / T1 resolver contract`), every task whose `## File Budget` adds or modifies production `.go` code MUST declare `labels: [harness-surface:harness-architect]`, while tasks whose `## File Budget` touches only templates, installed mirrors, docs, manifests, configs, or `_test.go` files declare `labels: [harness-surface:none]`:
  - **`14` `harness-surface:harness-architect` tasks**: `234.001-T`..`234.003-T`, `234.009-T`..`234.019-T` (every task that modifies production `.go` code, including `U11`–`U19` with behavioral RED helper stubs `UpsertReviewSectionFenced` in `U11`, `ReadBoundedJSONAndVerifyClosed` in `U12`, `ClassifyDriveRelativeCandidate` in `U13`, `RecordAndReadProcessLifecycleEvents` alongside `reviewlock_windows.go:133,150` in `U14`, `DiscoverMarkersInWorkspace` in `U15`, `isArchivedShipmentStatusValid` returning `status == "shipped" || (status == "archived" && archivedStatus == "shipped")` and wired directly into the production guard `!isArchivedShipmentStatusValid(statusVal, archivedStatusVal)` at `internal/checkpoint/finalize.go:343` in `U16`, `ThreeWayMergeCarryForward` with colocated `TestThreeWayMergeCarryForwardCleansUpTempDir` in `internal/gitops/sync_main_test.go` in `U17`, `IsStrictUTCTimestampZ` in `U18`, and `ResolveBehaviorEngineLines` using the registered behavior key `"shipment_ship_flat_cascade"` in `U19`).
  - **`6` `harness-surface:none` tasks**: `234.004-T`..`234.008-T`, `234.020-T` (of which `234.008-T` is the P-002 docs-only route candidate and the other `5` touch only templates/docs/manifests/configs/`_test.go` files, with zero production `.go` files: `234.020-T` touches only `.golangci.yml`, `internal/verifyworkspace/review_pattern_learning_contract_test.go`, and `internal/cli/kbdb_direct_mcp_test.go`).
