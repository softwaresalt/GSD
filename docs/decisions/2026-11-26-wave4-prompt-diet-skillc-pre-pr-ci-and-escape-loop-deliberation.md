---
title: "Architectural Deliberation: Wave 4 STE Prompt Diet, --lean Tool Profiles, SkillC Gate, Modular Pre-PR Linux CI Parity (154E1312 / CC5A1C6C), PR-Escape Learning Loop (9B349077) & Co-Surface Absorption (657E396F / E547CB70)"
description: "Mandatory P-021 C6 and Wave 4 architectural deliberation synthesizing U4.1-U4.3 (cold applyTo narrowing, --lean agent tools, STE >=35% static prompt diet, SkillC evidence gate, optional testdrive pack, and E547CB70 catalog) with 154E1312/CC5A1C6C modular pre-PR Linux CI parity, 9B349077 zero-LLM PR-escape learning loop + RC-01 detector graduation, and 657E396F model-routing mirror synchronization."
topic: "How should Wave 4 (the concluding wave of 947C9FD0 / stage-ship-workflow-and-reference-integration) integrate U4.1-U4.3 with 154E1312 modular pre-PR CI adapters, CC5A1C6C golangci-lint export-data v5 compatibility, 9B349077 PR-escape harvesting/pre-injection/graduation, 657E396F route synchronization, and E547CB70 reference-library truth alignment while preserving 100% of machine-checked verifyworkspace, frontmatter, and schema-ratchet contracts?"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
doc_type: "decision"
source: "docs/decisions/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-deliberation.md"
date: "2026-11-26"
source_stash:
  - "947C9FD0"
  - "E547CB70"
  - "154E1312"
  - "9B349077"
  - "CC5A1C6C"
  - "657E396F"
linked_artifacts:
  - "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
  - "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
  - "docs/plans/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-plan.md"
  - "docs/closure/249-S-242-F-closure.md"
  - "docs/closure/2026-11-26-249-s-runtime-verification.md"
  - "docs/memory/2026-11-25/2026-11-25-stage-249-s-wave3-session-lease-and-workflow-composites.md"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-05-05-agent-tool-list-completeness.md"
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
  - "docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-08-21-ast-based-structural-regression-guards-beat-line-regex.md"
  - "docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md"
tags:
  - "wave-4"
  - "ste-pro-max"
  - "tokenmasterx"
  - "skillc"
  - "testdrive"
  - "pre-pr-ci"
  - "pr-escape-loop"
  - "p-021"
---

# Architectural Deliberation: Wave 4 Prompt Diet, `--lean` Tool Profiles, `SkillC` Gate, Modular Pre-PR Linux CI Parity (`154E1312` / `CC5A1C6C`), PR-Escape Learning Loop (`9B349077`) & Co-Surface Absorption (`657E396F` / `E547CB70`)

## Problem Frame & `P-021 C5/C6` Triage Record

Waves 1–3 of the Stage & Ship Workflow & Reference Integration initiative (`247-S`/`ba78d99`, `248-S`/`a750d5d`+`ece3f24`, and `249-S`/`df3b6ce` via PR `#122`) established artifact-aware `gsd test-graph` inner-loop testing, two-speed reviews, Schema `1.5.0` (`workflow.pr_mode: "combined"`), semantic-only branch naming (`V13`), native Go `TOON` (`SPEC v4.4`), `TokenMasterX` `outputshape`, `gsd session` exclusive leases with `<= 320t` `attempt == 1` briefs and `ops.PhaseCapabilityCache` (`.gsd/runtime/capability-health-cache.json`), coarse `gsd workflow` composites, single-branch Draft-PR -> In-Branch Closure (`74AF1E14`), and `Waza` single-count `gsd tokenomics`.

Wave 4 is the **concluding wave** of the 4-wave refactor (`947C9FD0`). Grounded inspection of the live repository at `df3b6ce` (`370` active stash entries) surfaces four tightly coupled problem areas that converge on the Wave 4 surfaces:

1. **Static Prompt & Tool-Schema Bloat + Stale Route Drift (`U4.1`, `U4.2`, `AC10`, `657E396F`)**: Measured via `gsd tokenize --json`, `.github/agents/**/*.md` (`20` files: `3` pipeline agents + `2` installer/tuner global agents + `15` `.github/agents/subagents/*.agent.md` files) consumes **`90,684` static tokens** (`84,435t` across the `18` `U4.2` pipeline/subagent mirrors: `_ship` `38,015t`, `_orchestrator` `16,405t`, `_stage` `16,320t`, `subagents/adversarial-review` `3,877t`, plus `14` leaf review/research personas) and `.github/instructions/*.md` (`26` files) consumes **`60,306` tokens** (including `4,129t` in `backlogit-sql-schema` + `backlogit-yaml-header-tooling` loaded globally via `applyTo: '**'`). Meanwhile, agent/instruction templates and mirrors plus `.gsd/harness-manifest.yaml` `variables_used.ANCHOR_REVIEW_FAMILY` carry stale routes (`gemini-4-argon`, `gpt-6.1-sol`, `gemini-4-hydrogen`, `claude-sonnet-5.5`/`anthropic` on Tier-2 subagents and `auto-mergeinstall`/`auto-tune`, `_stage`/`_orchestrator` `reasoning_effort: "high"` vs `"medium"`, and `xhigh` vs `"high"` on `adversarial-review` + `11` Tier-1 subagents — `657E396F`).
2. **Pre-Completion Evidence Verification, Entry+Variable-Scoped Shared Manifest Digests & Optional `testdrive` Pack (`U4.3`, `E547CB70`)**: GSD needs a native Go `SkillC` pre-completion gate (`internal/gates/skillc_evidence.go`) validating candidate receipts *before* `task-finish` persistence and unifying shared `.gsd/harness-manifest.yaml` entry+`variables_used`-scoped digests so sequential template/mirror tasks never invalidate earlier receipts at `workflow pre-pr`; additive `1.6.0`/`1.2.0` registration of `.bin/testdrive(.exe)` across schemas, `schemacontracts`, `verifyworkspace`, `deploy`, and `install-harness` without mutating frozen `1.3.0`/`1.4.0`/`1.5.0`/`1.1.0` snapshots; and truthful `docs/reference-library.md` + `docs/capability-packs.md` catalog parity (`E547CB70`).
3. **Windows-to-Linux Initial Draft-PR CI Failures (`154E1312` + `CC5A1C6C`)**: `gsd workflow pre-pr` needs a modular, backend-neutral (`GuestRunner`) polyglot adapter substrate (`internal/preprci`) exporting clean `git archive` snapshots (pre-scanned in Go `archive/tar` for symlinks/hardlinks/devices/`..` before extraction into `0700` native Linux ext4 WSL2 or `--cap-drop=ALL` Docker workspaces), running generic CI-parity checks (repo-wide + changed-diff pure-Go Markdown lint, `GSD_SESSION_ID`-stripped ambient `pipeline-topology` inside a temporary `HEAD`-pinned Git clone using a candidate-built `gsd` binary on GSD dogfooding, LF/BOM checks), and shipping the `golang` adapter first (`GOOS=linux` cross-build/vet + per-package `go test -c`, `HEAD:<file>` `gofmt`, `+auto`-free `GOTOOLCHAIN=go<linterBuiltVersion>` resolving `CC5A1C6C`, and clean-HEAD `-race` + `golangci-lint`) while strictly respecting the `HOLD` on `F4078D0A`.
4. **Open PR-Escape Learning Loop (`9B349077`)**: Hosted Copilot `RC-1..RC-12` escapes require a deterministic, authorship-verified (`IsCopilotAuthor` + `TrustedDispositionPermissions`), prompt-injection-proof zero-LLM harvester (`gsd review harvest-pr <pr>` persisting SHA-256 observation IDs and rendering closed canonical `check_imperative` templates at selection time with zero raw PR comment prose), `<= 150`-token `escape-prompt` pre-injection into `rubber-duck` and caller-invoked `Adversarial Review`, and `<5s` read-only `RC-01` detector graduation (`graduate` preview-by-default, `--apply` persisting opt-in rule IDs) in `gsd gate pre-review`.

### Mandatory `P-021 C5/C6` Audit: Unconditional Duplicate Scan `(A)` & Late-Identifier Reconciliation `(B)`

Three scoped entries (`E547CB70`, `657E396F`, and `CC5A1C6C`) carry the literal `DEFERRED SCOPE EXPANSION` precedence marker, forcing this `Step 2` `deliberate` route prior to Wave 4 planning (`P-021 C6`). Full-text hold verification was also performed over `F4078D0A` (`docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md`).

| Stash ID | Kind / Priority | Originating Source Refs Carried Forward (`P-021 C6`) | Obligation `(A)` Unconditional Duplicate Scan (`370` Active Entries) | Obligation `(B)` Late-Identifier Reconciliation & Disposition |
|---|---|---|---|---|
| `E547CB70` | `task` / `low` (`DEFERRED SCOPE EXPANSION`) | `pr=#502`; `review_threads=[PRRT_kwDORzpWpM6pxz7M, PRRT_kwDORzpWpM6pyOZj]`; `branch=chore/worktree-carry-forward (no shipment)` | **`CLEAN DUPLICATE SCAN`** (`0` duplicates; `D328099A` and `37CE0C32` verified verbatim as distinct `backlog-md` schema/launcher items). | `0` `N/A` gaps (idempotent no-op). **Disposition: ABSORB** into `U4.3c` (`243.004-T`, `source_stash_id: E547CB70`). |
| `657E396F` | `chore` / `high` (`DEFERRED SCOPE EXPANSION`) | `task=239.011-T`; `feature=239-F`; `shipment=246-S`; `pr=#114`; `merge_commit=982dd209bfe01a38e9d57eb784ca111343bba839`; `reviewed_head=c2d2faa531004092dbfdad8768b88abaeec38f6f`; `review_thread=N/A (threadless local-review/runtime capture)` | **`CLEAN DUPLICATE SCAN`** (`0` duplicates across `370` active entries). | Previously reconciled (`DISCOVERY-STATUS: RECONCILED`); **`no late identifier found`** for threadless `review_thread=N/A` (idempotent no-op). **Disposition: ABSORB** across `U4.0c`, `U4.1`, `U4.2a` (`243.015-T`, `source_stash_id: 657E396F`), and `U4.2b` (including `auto-mergeinstall`, `auto-tune`, Tier-1 `xhigh -> high`, `Reviewer-B`, and `configAuthoritative` `ANCHOR_REVIEW_*`). |
| `CC5A1C6C` | `bug` / `high` (`DEFERRED SCOPE EXPANSION`) | `task=242.012-T`; `feature=242-F`; `shipment=249-S`; `pr=#122`; `merge_commit=df3b6ce8096d7567cc8fe09d0f899f53d27215e4`; `last_code_affecting_head=379703db7c2fafc602b94808963df32e77d9a42e`; `review_thread=N/A (threadless local runtime-verification capture)` | **`CLEAN DUPLICATE SCAN`** (`0` active duplicates; historical `8F30C7A9` is archived and `154E1312` is the architectural feature spec citing Gap #2). | **Reconciled in place via `backlogit stash edit CC5A1C6C`**: recovered **`pr=#122`**, **`merge_commit=df3b6ce8096d7567cc8fe09d0f899f53d27215e4`**, and **`last_code_affecting_head=379703db7c2fafc602b94808963df32e77d9a42e`** from `docs/closure/249-S-242-F-closure.md`, `docs/closure/2026-11-26-249-s-runtime-verification.md`, and `checkpoint-20261126-192447.json`; **`no late identifier found`** for `review_thread=N/A`. **Disposition: ABSORB** into `U4.4b` (`243.007-T`, `source_stash_id: CC5A1C6C`). |
| `947C9FD0` | `epic` / `high` | Operator intake (`2026-11-23`, `R1`–`R6` optimization spec) | **`CLEAN DUPLICATE SCAN`** (`0` duplicates). | Non-deferred epic concluding in Wave 4. **Disposition: INCLUDE & RETIRE AT WAVE 4 CLOSURE** (`243-F` `source_stash_id: 947C9FD0`). |
| `154E1312` | `feature` / `high` | Operator intake (`2026-11-26`, `target: Wave 4 / gsd workflow pre-pr --linux-ci` + polyglot adapter refinement) | **`CLEAN DUPLICATE SCAN`** (`0` duplicates; `F4078D0A` verified distinct & held). | Non-deferred Wave 4 feature. **Disposition: INCLUDE** (`243.002-T` `source_stash_id: 154E1312`). |
| `9B349077` | `feature` / `high` | Operator feature (`2026-11-25`, Waves 2–4 PR-escape learning loop) | **`CLEAN DUPLICATE SCAN`** (`0` duplicates). | Non-deferred Wave 4 concluding integration feature. **Disposition: INCLUDE** (`243.003-T` `source_stash_id: 9B349077`). |
| `F4078D0A` | `feature` / `high` (`HOLD`) | Operator intake (`2026-11-20T19:17:35Z`, carries explicit `HOLD`) | Verified distinct from `154E1312`. | **Disposition: DO NOT HARVEST OR CLAIM (`HOLD` RESPECTED)** — remains untouched and active in `.backlogit/stash.jsonl`. |

---

## Grounded Codebase & Review-Hardened Findings

1. **Entry+Variable-Scoped Shared Manifest Digests (`P1-1`)**:
   * Sequential template/mirror tasks (`U4.1`, `U4.1c`, `U4.2a`, `U4.2b`) each update `.gsd/harness-manifest.yaml` LF SHA-256 checksums so `verifyworkspace` stays green at every commit. Projecting `.gsd/harness-manifest.yaml` inside `gates.ComputeOwnedPathsDigest(ctx, workspace, commitOrHEAD, owned)` to `(schema_version, artifacts[] entries matching owned paths, and variables_used keys referenced by owned .tmpl files or declared under ## Manifest Variables)` preserves receipt validity across sequential manifest tasks while failing closed on any drift in a task's own files, manifest entries, or owned variables (and full-manifest checksum verification runs at every commit and inside `workflow pre-pr`).
2. **Single Schema-Version Authority & Green `deploy`/`verifyworkspace` Commit Boundaries (`P0-2`)**:
   * `schemacontracts.SupportsWorkflowRefactorSchemaVersion` (`"1.5.0" || "1.6.0"`) is the sole version authority consumed by `gates/topology.go` (`lines 50, 56, 79`), `testgraph/testgraph.go:244`, and `verifyworkspace/verify.go:2261`, while `SummarizeSchemaContract` keeps `CurrentVersion` at `"1.3.0"` (`config`) and `"1.1.0"` (`manifest`/`profile`) with additive-sibling `"current"` status for `1.6.0`/`1.2.0`. Sequencing `U4.1b` (`deploy.go` + `deploy_test.go` after `U4.0b` in Wave 3 and ahead of `U4.1` in Wave 5, scaffolding `1.6.0` when `testdrive` is selected with a fixture registry in Wave 3 and live-registry verification in `U4.6`, probing `.bin/testdrive` safely via `ops.ResolveContainedPath` + `os.Lstat` + `git ls-files` refusal + `ops.ExecFixedArgv`, and asserting `len(RegistryPacks(repoRoot))` dynamically) keeps `go test ./...` green at every single commit.
3. **Machine-Checked Predicate & Slice-Anchor Inventory (`U4.1`, `U4.2a`, `U4.2b`)**:
   * `U4.2a`/`U4.2b` STE compression (`84,435t -> <= 54,882t`, `>= 35%` reduction across the `18` `U4.2` mirrors) preserves: all `11` `workflow_refactor_contract_test.go` pairs (including `pr-lifecycle`'s `* **` + `` `combined` `` + `**`, `* **` + `` `split` `` + `**`, and `"Shape diagnostics with"` slice terminators), byte-exact `### Operation Substrate Invocation Contract (P-001 / D1)`, `review_pattern_learning_contract_test.go` byte-exact sections (`Step 1.5`, `Post-Fix Delta Check`, `Stage-run analysis posture`, `Step 3c`, `Step 4b`, `Step 6b`, `Stage-Handback Rule`, `Restore Contract`), `review/SKILL.md` fence-inclusive zero-`{{...}}` + `2`-occurrence `Python Reviewer` render parity, `shipment_documentation_audit_contract_test.go` anti-duplication `A4`, `_stage`'s `stageBlockStart`..`"\n6. **Record"` + `` `features.sizing: true` (the same ``, `CheckEscalationChainDirectiveParity`, `for the **<project>** repository`, single-line comma-separated explicit `tools:` allowlists with `checkpoint.BacklogitToolDeclarations()` parity (`activation_test.go`), and standalone unnested `{{#TOOL_SCOPE backlog-md}}` / `{{/TOOL_SCOPE}}` markers.

---

## Chosen Architecture (`17` Width-Isolated Tasks Across `9` Waves)

1. **Modular Backend-Neutral `internal/preprci` + `golang` Adapter (`154E1312` + `CC5A1C6C`)**:
   * `Adapter` interface (`ID()`, `Detect(profile, cfg, workspaceRoot) []AdapterTarget`, `RunHostChecks(ctx, target, req) (AdapterReport, error)`, `RunIsolatedLinuxChecks(ctx, guest GuestRunner, target AdapterTarget, req CheckRequest) (AdapterReport, error)`) where `preprci` owns `archive/tar`-verified `git archive` extraction into `0700` WSL2 ext4 (`wslpath`/`--force-local`), hardened `--cap-drop=ALL` Docker (`defer docker rm -f`), or contained native-Linux `.gsd/runtime/tmp/gsd-ci-check-*` (`WorkspaceRoot: snapshotDir`), stripped credential env, workspace-contained `TEMP`/`TMP`/`TMPDIR`/`GOTMPDIR`/`GOLANGCI_LINT_CACHE`, temporary `HEAD`-pinned Git clone for candidate-`gsd` ambient `pipeline-topology`, and `+auto`-free `GOTOOLCHAIN=go<linterBuiltVersion>`.
2. **Authorship-Verified Zero-Raw-Prose `internal/reviewescape` + Read-Only `RC-01` Detector (`9B349077`)**:
   * Enforces `IsCopilotAuthor` + `TrustedDispositionPermissions`, stores SHA-256 observation IDs with zero raw PR comment text, renders `check_imperative` from a closed Go template map at selection time via `ReadEscapeIndex` (`<= 150` tokens), previews graduations by default (`graduate`) and writes opt-in rule IDs (`RC01_ROLE_BOUNDARY_DRIFT`, `RC01_P014_AUTHORITY_LEAK`, alongside always-active built-ins `RC01_MD041_DOCS` and `RC01_COMPOUND_REFS_COUNT`) only on `graduate --apply`, consumed read-only by `<5s` `RC-01` in `gsd gate pre-review`.
3. **Explicit Enumerated `--lean` `tools:` Allowlists, Caller-Owned `adversarial-review` Persistence & Complete `657E396F` Sync (`U4.1`–`U4.6`)**:
   * Replaces all bare `vscode`/`execute`/`search/*` wildcards with explicit enumerated sub-tool allowlists across `_orchestrator`, `_stage`, `_ship`, `adversarial-review`, and all `14` leaf review/research personas, keeps `checkpoint.BacklogitToolDeclarations()` identical across `_orchestrator`/`_stage`/`_ship` `.tmpl` and `.md`, makes `adversarial-review` (`1` of `15` `.github/agents/subagents/*.agent.md` files) return consensus reports/patches to its caller (`zero edit/*` and `zero execute/*` across `adversarial-review` + `13` leaf subagents; explicit `execute/runInTerminal` only on `evidence-consistency-reviewer`), and synchronizes all `657E396F` routes + `testdrive` governance/installer surfaces across `17` cleanly sequenced tasks (`243.001-T`..`243.017-T`) under Feature `243-F` / Shipment `250-S`.
