---
title: "Product Spec - Ship Velocity, Local Cross-OS Verification, and Lean Adversarial Review"
description: "Requirements for zero-duplication local cross-OS pre-PR verification, lean 3-core + diff-triggered adversarial review, structured delta re-review packets, shared-file receipt continuity, and Windows runtime hygiene across GSD and installed customer workspaces"
doc_type: spec
source: "docs/product-specs/2026-12-02-ship-velocity-local-cross-os-and-lean-review-requirements.md"
date: "2026-12-02"
source_stash_ids: []
source_research:
  - "docs/plans/2026-11-29-single-binary-install-bootstrap-plan.md"
  - "docs/product-specs/2026-11-29-single-binary-install-bootstrap-intent.md"
  - "internal/cli/workflow_cmd.go"
  - "internal/cli/review_cmd.go"
  - "internal/testgraph/testgraph.go"
  - "internal/deploy/deploy.go"
  - "internal/ops/mcp.go"
  - "templates/agents/_ship.agent.md.tmpl"
  - "templates/agents/_orchestrator.agent.md.tmpl"
  - "templates/skills/review/SKILL.md.tmpl"
  - "templates/skills/gsd-dark-mode/SKILL.md.tmpl"
  - "templates/scripts/start.ps1.tmpl"
  - "templates/scripts/start.sh.tmpl"
  - "templates/ci/ci.yml.tmpl"
scope: deep
handoff_status: ready_for_deliberation
dark_factory_ready: false
requirement_ids:
  - "R1"
  - "R2"
  - "R3"
  - "R4"
  - "R5"
  - "R6"
  - "R7"
  - "R8"
  - "R9"
  - "R10"
  - "R11"
  - "R12"
  - "R13"
  - "R14"
---

# Ship Velocity, Local Cross-OS Verification, and Lean Adversarial Review

## Problem Frame

GSD's Stage-to-Ship pipeline enforces strong correctness, security, and cross-OS
guarantees, but Shipment `251-S` (`244-F`, Single-Binary Install Bootstrap)
exposed compounding orchestration, verification, and review bottlenecks that
stretch medium-to-large shipments into **10–16 recovery sessions** and
multi-hour wall-clock delivery cycles. Because GSD compiles its own workflow
primitives from `templates/**` into both the GSD repository and every consumer
workspace installed or tuned via `gsd install` / `auto-mergeinstall` /
`auto-tune`, any friction in `_Ship`, `review`, `gsd workflow`, or `start.{ps1,sh}`
directly taxes both GSD dogfood throughput and customer cost-per-shipment.

### Cost and Latency Telemetry Observed in Shipment `251-S` (`244-F`)

Six concrete failure and latency multipliers accounted for the vast majority of
non-implementation time and token spend during `251-S`:

1. **Duplicate local full-suite executions**: `_Ship` instructions and operator
   safety habits triggered manual `go test -count=1 ./...` runs immediately
   before `gsd workflow pre-pr --linux-ci` ran the exact same host + WSL Linux
   suites again, and re-ran them after non-code documentation or audit commits.
   Uncached package wall-clock costs compounded on every repetition:
   * `internal/gates`: `505s`
   * `internal/cli`: `447s`
   * `internal/eval/benchmark`: `336s`
   * `internal/deploy`: `329s`
   * `TestKBDBDirectMCPStdioConformance`: `91s` alone (spawning a live `kbdb serve`
     daemon + ONNX embedding model initialization while contending with concurrent
     `-p` package builds/tests)
2. **Full 10-persona re-reviews over the entire branch diff on tiny fixes**:
   After remediating localized `P0`/`P1` defects touching **3 files (~70 lines)**,
   Cycle `2+` invalidated prior `PASS` verdicts and re-dispatched all **10**
   adversarial review personas across all **86 changed files** (~45 minutes of
   subagent wall-clock latency and high token burn per cycle, reaching Cycle 9+).
3. **Fragile free-text `REVIEWER_ACK` and snapshot ceremonies**: Reviewers had to
   emit prose-formatted `REVIEWER_ACK` strings and inspect ad hoc snapshot copies
   vulnerable to Windows `core.autocrlf` CRLF normalization false positives.
   Minor prose formatting drift caused deterministic gate rejections despite clean
   underlying code findings.
4. **Shared-file task receipt invalidation**: Sequential sibling tasks in `251-S`
   (`244.007-T..244.011-T`) legitimately evolved shared files such as
   `internal/deploy/deploy.go`, and End-of-Ship `P-021 C1` review fixes further
   refined those files. Because `internal/cli/workflow_cmd.go` checked task
   `OwnedPathsDigest` against current `HEAD` rather than each task's completion
   commit + authorized shipment lineage, later sibling tasks and review fixes
   invalidated earlier task receipts and forced synthetic 1-line sync commits or
   receipt rebuilds.
5. **Cold checkpoint-restart ceremonies on unrelated Windows flakes**: Transient
   failures in untouched packages with `0` dependency edges from `main...HEAD` —
   specifically Stash `8CD9213D` (`internal/startupscript`
   `raced_ancestor_swap_stays_contained` 1ms NTFS rename/symlink race) and Stash
   `14828FE4` (`internal/session` `TestMarkInBranchClosedRejectsSplitLease`
   stalling in `syscall.CloseHandle` under Windows Defender temp-dir scanning) —
   forced full `_Ship` checkpoint halts, `_Stage` `P-021 C6` triage detours, and
   cold `_Ship` lease resumptions instead of bounded in-session isolation + retry.
6. **Windows `.bin/gsd.exe` MCP binary file-locking and temp-dir accumulation**:
   Running `gsd mcp` directly from `.bin/gsd.exe` holds an OS image lock on
   Windows (`ERROR_SHARING_VIOLATION`), blocking `go build -o .bin/gsd.exe` and
   self-update flows, while thousands of unpruned `.gsd/runtime/tmp/go-build*`
   directories amplify Windows Defender real-time handle-close latency.

## Explicit Operator Constraint: Keep Cross-OS & Full-Suite Verification Local

### Why Cloud-Only Deferral Is Explicitly Rejected

Deferring full-suite or Linux cross-OS verification (`--linux-ci` / WSL /
cross-target `GOOS` compilation and tests) to GitHub Actions cloud CI is
**rejected as a product direction**:

* **Constrained/paid runner budget**: GitHub Actions runner minutes (especially
  matrix builds and multi-OS runners across private and organization repos) are
  a metered, constrained budget for GSD and its customers.
* **High feedback-loop latency**: Discovering a Linux path-separator bug, POSIX
  permission mismatch, or cross-package regression only after pushing to cloud CI
  replaces a fast local edit-verify loop with slow push -> queue -> runner
  provisioning -> timer-poll -> `fix-ci` cycles.
* **Pre-push quality bar**: Every PR opened or marked ready by `_Ship` MUST
  already pass host + cross-OS (`--linux-ci`) verification locally before cloud
  CI ever triggers, so cloud CI serves as a single clean attestation pass rather
  than a debugging environment.

### Requirements: Fast, Zero-Duplication Local Cross-OS Verification (`R1`–`R3`)

* **R1. Single Pre-PR Execution with Tree-SHA Receipt (Zero Local Duplication)**:
  `_Ship` and `gsd workflow pre-pr --linux-ci` MUST execute the local pre-PR
  host + Linux/WSL verification gate **at most once per code-affecting tree
  state**:
  * `_Ship` agent instructions and skills (`templates/agents/_ship.agent.md.tmpl`,
    `templates/skills/pr-lifecycle/SKILL.md.tmpl`, `templates/skills/gsd-dark-mode/SKILL.md.tmpl`,
    and installed `.github/**` mirrors) MUST forbid standalone manual full-suite
    `go test ./...` (or stack-equivalent full-suite) invocations immediately
    prior to `gsd workflow pre-pr --linux-ci`.
  * `gsd workflow pre-pr` MUST persist a deterministic pre-PR verification
    receipt keyed by the **code-relevant Git tree SHA** (or filtered blob-hash
    manifest excluding non-executable prose paths under `docs/**` and
    `.backlogit/**` audit/closure metadata when no code, config, schema,
    script, or template path changed) plus tool/runtime version fingerprint and
    `--linux-ci` mode flag.
  * Subsequent `gsd workflow pre-pr --linux-ci` invocations whose code-relevant
    tree digest matches a passing receipt MUST short-circuit in `<2s` with an
    explicit `PRE_PR_RECEIPT_REUSED` attestation instead of re-running the host
    or WSL Linux test suites after docs, closure, or memory commits.
* **R2. Graph-Selective `-count=1` + Content-Addressed Caching for Zero-Edge Packages**:
  Inside local pre-PR runs (both native host OS and WSL `--linux-ci`), GSD MUST
  combine full workspace coverage with dependency-graph selectivity via
  `gsd test-graph` (`internal/testgraph/testgraph.go`):
  * All packages directly modified in `main...HEAD` and all transitive
    reverse-dependency packages (`>= 1` impact edge in `gsd test-graph`, plus
     full-invalidation fallback when `go.mod`, `go.sum`, toolchain config, shared
    build scripts, or global test harnesses change) MUST execute uncached with
    `-count=1` (or the target stack's uncached flag) on both host OS and WSL
    Linux to catch real regressions, race conditions, and cross-OS defects
    locally.
  * Untouched **zero-edge packages** (`0` reverse-dependency edges from
    `main...HEAD`) MUST remain in the pre-PR invocation WITHOUT `-count=1`,
    allowing Go's content-addressed build/test cache (`GOCACHE`, or the target
    stack pack's content-addressed runner cache such as Vitest/Jest/Pytest/Cargo
    cache in customer workspaces) to satisfy unchanged zero-edge packages in
    milliseconds while still guaranteeing compile + cached-pass coverage across
    100% of packages.
* **R3. Subprocess-Heavy Live-Daemon Test Serialization**:
  Tests that spawn heavy external daemons, embedded databases, or ML/ONNX
  runtimes (such as `TestKBDBDirectMCPStdioConformance` spawning `kbdb serve` +
  ONNX model load taking `~91s`, or heavy multi-binary integration suites) MUST
  be isolated from concurrent `-p` package CPU/IO starvation:
  * GSD MUST support a deterministic two-phase local test execution lane (via
    explicit test-name convention, build/runtime metadata, or serialized daemon
    gate in `gsd workflow pre-pr`): phase 1 runs standard parallel packages at
    bounded concurrency, and phase 2 runs heavy live-daemon conformance tests
    with `-p 1` (serialized package concurrency) so CPU/disk contention from 30+
    parallel compilations never causes false daemon startup or `CloseHandle`
    timeouts locally.

## Deep-Dive Evaluation: Do We Really Need 10 Adversarial Reviewers?

### Analysis of the Current 10-Persona End-of-Ship Roster

During `251-S`, dispatching 10 separate LLM personas on every review pass
revealed a steep Pareto distribution: **3 personas produced virtually 100% of
actionable `P0`/`P1` defect discovery**, 4 personas were valuable *only* when
specific file classes or lifecycle phases were active, and 3 personas duplicated
deterministic CLI gates or generated style/preference churn that stalled
convergence.

### 10-Persona Value, Overlap & Signal-to-Noise Matrix

| # | Current Persona | Observed `251-S` Signal & Defect Yield | Overlap / Failure Mode | Target Disposition |
|---|---|---|---|---|
| 1 | `Correctness Reviewer` | **Highest `P0`/`P1` defect yield**: caught `gsd home` `.bin` zip precedence (`U4`/`U12`), `--json` stdout pollution (`U7`/`U8`), and `.bin` version-mismatch masking. | Low overlap; focused directly on invariants, edge cases, state transitions, and error contracts. | **KEEP — Core Always-On #1** |
| 2 | `Security Reviewer` | **High unique security signal**: caught `SourceKind` trust-boundary `P0` and `BootstrapPlan` post-seal mutation/clone gap (`U11`), plus download digest, symlink/reparse, and path containment checks. | Minimal overlap on code/config/script diffs; unnecessary only on pure prose docs-only diffs. | **KEEP — Core Always-On #2** (on all code, script, config, template, and schema diffs) |
| 3 | `rubber-duck` | **High cross-cutting signal**: holistic cross-file bug, design coherence, maintainability, and `P-021 C1` scope sanity check without narrow checklist tunnel-vision. | Subsumes `Maintainability Reviewer` when routed to an independent/anchor model family (`anchor_review`) for true vendor diversity. | **KEEP — Core Always-On #3 (Independent Cross-Model Generalist)** |
| 4 | `Concurrency Reviewer` | High value **only** when diffs touch goroutines/threads, channels, mutexes, file locks, atomic ops, or child process groups. | **0% signal / 100% noise & cost** on sequential CLI logic, JSON schemas, templates, and docs. | **CONVERT TO DIFF-TRIGGERED CONDITIONAL** (concurrency/locking/process tokens or paths only) |
| 5 | `Architecture Strategist` | High value during Stage `impl-plan` (`plan-review`) and Cycle 1 of large structural diffs (`>3` packages or new module boundaries). | Low value and **high scope-creep risk** in Cycle `2+` bug-fix loops where architecture is already locked by the reviewed plan. | **STAGE `plan-review` + CYCLE-1 STRUCTURAL DIFFS ONLY** (`>3` packages / module boundaries; never Cycle `2+` bug fixes) |
| 6 | `Maintainability Reviewer` | **Zero unique `P0`/`P1` signal** in `251-S`; emitted `P2`/`P3` style preferences and withheld ACKs in Cycle 9. | **70%+ overlap** with `Architecture Strategist`, `rubber-duck`, and deterministic linters (`golangci-lint` / stack linters). | **RETIRE / FOLD INTO `rubber-duck` + DETERMINISTIC LINTERS** |
| 7 | `Scope Boundary Auditor` | Flagged file-budget and scope questions that are already governed by task/shipment `File Budget` manifests and `P-021 C1`. | `File Budget` compliance is 100% machine-checkable via `leaf-diff` / `pre-review`; `P-021 C1` belongs as a structured boolean on Core Triad findings. | **REPLACE PROSE PERSONA WITH DETERMINISTIC `leaf-diff` / `File Budget` GATE + `c1_in_scope` FIELD ON CORE TRIAD** |
| 8 | `Constitution Reviewer` | Audited workspace containment, `P-008`, `P-009`, `P-011`, and `P-016` rules that CLI gates already enforce deterministically. | **~90% duplicate** of `gsd verify-workspace`, `gsd gate pre-review`, `gsd gate line-endings`, and `markdownlint`; remaining safety checks overlap `Security Reviewer`. | **REPLACE MECHANICAL PRINCIPLES WITH DETERMINISTIC GATES + FOLD NON-MECHANICAL SAFETY INTO `Security Reviewer`** |
| 9 | `Template Integrity Reviewer` | High value when `.tmpl` placeholders, `.github/**` frontmatter, or `schemas/**` contracts change. | **Zero value** when templates/schemas are untouched; mechanical frontmatter, placeholder, and cross-ref checks belong in `gsd verify-workspace`. | **CONVERT TO DIFF-TRIGGERED CONDITIONAL (`templates/**`, `.github/**`, `schemas/**` ONLY) + EXPAND `verify-workspace`** |
| 10 | `Evidence Consistency Reviewer` | Valuable **once** when auditing `docs/closure/*.md`, plan-review manifests, and PR readiness artifacts. | Running on every inner code-fix cycle caused historical archive noise (`170-S`) and ACK stalls in `251-S` before closure existed. | **PHASE-GATE TO CLOSURE / `plan-review` ONLY** (remove from inner code-fix review cycles) |

### Target Roster Summary

* **Core Always-On Triad (3 personas)**: `Correctness Reviewer`, `Security Reviewer`
  (skipped only on pure `docs/**` prose-only routes), and `rubber-duck` (routed
  to `model_routing.anchor_review` / alternate vendor family for genuine
  cross-model diversity).
* **Diff-Triggered Specialists (0–2 personas in Cycle 1)**: `Concurrency Reviewer`
  (triggered by concurrency/locking/process primitives in diff),
  `Architecture Strategist` (Stage `plan-review` + Cycle 1 only when `>3`
  packages or module boundaries change), and `Template Integrity Reviewer`
  (triggered only when `templates/**`, `.github/**`, or `schemas/**` change),
  plus `Evidence Consistency Reviewer` gated strictly to Stage `plan-review` and
  Ship Phase 2 closure (`docs/closure/**`).
* **Net Cycle-1 Impact**: Cuts Cycle 1 adversarial review fan-out from **10
  always-on personas** to **3–5 targeted personas**, reducing Cycle 1 review
  token spend and wall-clock latency by **~60–70%** while preserving 100% of
  the high-signal `P0`/`P1` defect detectors observed in `251-S`.

### Requirements: Lean, Diff-Triggered Adversarial Review Roster (`R4`–`R6`)

* **R4. Core 3-Reviewer Always-On Triad with Cross-Model Diversity & `c1_in_scope` Tagging**:
  End-of-Ship Cycle 1 code review MUST dispatch the **Core Triad** (`Correctness Reviewer`,
  `Security Reviewer`, and `rubber-duck`) as the baseline always-on roster for
  any non-docs-only shipment:
  * `rubber-duck` MUST resolve its model route via `model_routing.anchor_review`
    (falling back to an alternate configured tier/vendor when distinct from
    `_Ship`'s primary route) so every shipment receives independent cross-model
    generalist scrutiny covering cross-file bugs, design simplicity, and
    maintainability without a separate `Maintainability Reviewer` persona.
  * Every finding emitted by any active reviewer MUST include a mandatory
    boolean `c1_in_scope` classification (`P-021 C1`: whether the defect is
    introduced/touched by the current shipment plan vs. pre-existing out-of-scope
    debt eligible for `P-021 C2` stash capture).
* **R5. Deterministic Diff-Triggered Specialist Dispatch & Phase-Gated Evidence Review**:
  Specialist personas MUST be selected deterministically from the committed diff
  and workflow phase (computed by `gsd review prepare-packet` / `gsd gate pre-review`,
  never guessed ad hoc by prose):
  * `Concurrency Reviewer` dispatches **if and only if** added/modified hunks in
    the diff match concurrency/process/locking indicators (e.g., `go `,
    `sync.`, `chan `, `atomic.`, `errgroup`, `exec.Command`, `flock`,
    `LockFileEx`, `CreateProcess`, `Thread`, `async`/`await` worker pools, or
    lockfile/session-lease packages).
  * `Architecture Strategist` dispatches during Stage `plan-review` and in Ship
    **Cycle 1 only** when the diff modifies `>3` distinct packages/modules,
    introduces a new package/module, or alters public CLI/schema/MCP contracts;
    it MUST NOT run in Cycle `2+` bug-fix re-reviews unless the remediation
    itself crosses into a new package outside the Cycle 1 package set.
  * `Template Integrity Reviewer` dispatches **if and only if** the diff touches
    `templates/**`, `.github/**`, or `schemas/**`.
  * `Evidence Consistency Reviewer` dispatches **only** during Stage
    `plan-review` and Ship closure readiness (`docs/closure/**` / closure audit
    phase), never during inner code-fix Cycles `1..N` prior to closure drafting.
* **R6. Retirement of Redundant Prose Personas into Deterministic CLI Gates**:
  `Maintainability Reviewer`, `Scope Boundary Auditor`, and `Constitution Reviewer`
  MUST be retired from the End-of-Ship LLM persona roster and replaced by
  deterministic enforcement:
  * `gsd gate pre-review` / `leaf-diff` enforces `File Budget` and shipment
    ownership deterministically (`Scope Boundary Auditor` replacement).
  * `gsd verify-workspace`, `gsd gate pre-review`, `gsd gate line-endings`, and
    `markdownlint` enforce mechanical constitutional invariants (`P-008`,
    `P-009`, `P-011`, `P-016`, template frontmatter/placeholders/cross-refs),
    while non-mechanical trust-boundary and containment checks are explicitly
    owned by `Security Reviewer` (`Constitution Reviewer` replacement).
  * Deterministic linters (`golangci-lint` or the target workspace's configured
    stack linter) plus `rubber-duck` own maintainability/dead-code hygiene
    (`Maintainability Reviewer` replacement).

## CLI Review-Packet Builder, Delta Re-Review & MCP Projections (`R7`–`R9`)

* **R7. Native `gsd review prepare-packet` & Structured JSON Reviewer Contract**:
  GSD MUST provide a native Go CLI command `gsd review prepare-packet` (and
  paired validator `gsd review validate-verdict` / `record-cycle`) that builds a
  deterministic, LF-normalized review packet under
  `.gsd/runtime/tmp/review-packet/<head_sha>/` in `<1s` directly from the Git
  object database (never working-tree copies):
  * Exports LF-normalized committed `HEAD` blobs for changed files, `branch.diff`
    (`merge-base(main, HEAD)..HEAD`), `delta.diff`
    (`last_reviewed_head..HEAD` when `cycle >= 2`), `impact_neighborhood.json`
    (direct callers/importers from `gsd test-graph`), `required_roster.json`
    (the exact deterministic persona list from `R4`–`R5`), and
    `escape_checks.json` (deterministic pre-checks for raw shell escapes,
    line-ending anomalies, file-budget status, and untracked/foreign overlap).
  * Eliminates ad hoc PowerShell/Bash snapshot scripts and Windows
    `core.autocrlf` CRLF false positives.
  * Replaces brittle free-text `REVIEWER_ACK` prose parsing with a strict,
    machine-validated JSON reviewer output contract containing:
    `schema_version`, `persona`, `cycle`, `ack_head_sha`, `scope_mode`
    (`full_branch` | `delta`), `verdict` (`PASS` | `FAIL`), and `findings[]`
    (each with `id`, `severity` `P0..P3`, `file`, `line_range`, `c1_in_scope`,
    `summary`, and `remediation`).
* **R8. Non-Invalidation of Prior `PASS` Verdicts & Delta-Scoped Cycle `2+` Re-Review**:
  Remediation commits in Cycle `2+` MUST NOT wipe out `PASS` verdicts on
  untouched files from earlier cycles:
  * When `HEAD` advances from `last_reviewed_head` to `new_head`, prior `PASS`
    attestations remain valid for all files untouched in
    `git diff --name-only last_reviewed_head..new_head` outside the direct
    caller impact neighborhood.
  * Cycle `2+` MUST dispatch **only**:
    1. The specific persona(s) whose prior cycle verdict was `FAIL` (i.e., the
       reviewer(s) that raised the remediated `P0`/`P1` findings), **plus**
    2. `rubber-duck` as an independent cross-model regression guard, **plus**
    3. Conditional escalation of `Security Reviewer` or `Concurrency Reviewer`
       **only if** `delta.diff` introduces new security-sensitive paths/tokens
       or concurrency primitives not already cleared by that specialist.
  * Cycle `2+` reviewers inspect `delta.diff`, the full committed `HEAD` blobs
    of files touched in `last_reviewed_head..new_head`, and direct callers from
    `impact_neighborhood.json` (`gsd test-graph` / `engram` symbol callers),
    explicitly verifying that prior `P0`/`P1`s are resolved and no regression
    was introduced — cutting a typical 3-file bug-fix re-review from **10
    personas / ~45 minutes** to **2 personas / ~90 seconds**.
* **R9. Optional Read-Only `gsd mcp` Git Object Projections**:
  `internal/ops/mcp.go` SHOULD expose bounded, read-only, containment-validated
  MCP projections (`git_diff` and `git_show_blob`, registered with `MCP: true`
  in `ops.DefaultRegistry()` and `.mcp.json` allowlists, never accepting raw
  shell strings or arbitrary Git flags) so review and planning subagents can
  read exact LF-normalized committed blobs and bounded commit-to-commit diffs at
  `ack_head_sha` without materializing extra filesystem copies when incremental
  context beyond the prepared packet is needed.

## Shipment Receipt Continuity, Flake Resilience, Windows Hygiene & Parity (`R10`–`R14`)

* **R10. Shipment-Scoped Shared-File Receipt Continuity in `workflow_cmd.go`**:
  `internal/cli/workflow_cmd.go` MUST validate task completion receipts against
  shipment-scoped Git lineage rather than requiring every task's `OwnedPathsDigest`
  to remain frozen at `HEAD` across sibling tasks and review fixes:
  * Each task receipt (`task_id`, `completion_commit_sha`, `owned_paths`,
    `owned_paths_digest`) MUST validate cleanly at its recorded
    `completion_commit_sha` (proving `completion_commit_sha` is an ancestor of
    `HEAD` on the shipment branch and its `owned_paths_digest` matched the
    committed blobs at `completion_commit_sha`).
  * Subsequent commits in `completion_commit_sha..HEAD` that modify a shared
    path MUST be permitted without invalidating the earlier task's receipt
    **provided** every modifying commit is either (a) attested by a sibling task
    receipt belonging to the **same active shipment manifest**, or (b) an
    attested Cycle `1..N` `P-021 C1` review-remediation / closure commit within
    the shipment's union `File Budget`.
  * Unattested out-of-budget mutations still fail closed, while synthetic 1-line
    sync commits and cascading receipt rebuilds across sibling tasks sharing
    files like `internal/deploy/deploy.go` are eliminated.
* **R11. In-Session Zero-Edge Flake Retry & Non-Blocking `P-021 C2` Stash Capture**:
  When a local test fails during `_Ship` verification in a package that has
  **`0` reverse-dependency edges** from `main...HEAD` in `gsd test-graph` (and
  zero diff in `main...HEAD` for that package and its test fixtures):
  * `gsd workflow` / `_Ship` MUST execute **1 bounded, isolated single-package
    retry** (`-p 1 -count=1` on that package alone) in-session.
  * If the isolated retry **passes**, `gsd workflow` records a structured
    `ZERO_EDGE_FLAKE_RECOVERED` telemetry event, appends a non-blocking
    `P-021 C2` `DEFERRED SCOPE EXPANSION` bug entry to `.backlogit/stash.jsonl`
    with exact test name, failure log excerpt, `HEAD` SHA, and `0`-edge proof
    (matching the pattern of `8CD9213D` and `14828FE4`), and **continues `_Ship`
    in-session** without triggering a checkpoint halt or `_Stage` restart loop.
  * If the isolated retry **also fails**, OR if the failing package has `>= 1`
    dependency edge from `main...HEAD`, verification MUST fail closed immediately
    as a real regression.
* **R12. Startup Temp Auto-Pruning & Shadow-Copied `gsd mcp` Execution on Windows**:
  To eliminate Windows Defender handle-close stalls and `.bin/gsd.exe` binary
  file locks:
  * `start.ps1` / `start.sh` (and `templates/scripts/start.{ps1,sh}.tmpl`) MUST
    auto-prune stale `.gsd/runtime/tmp/go-build*` (and stale
    `.gsd/runtime/tmp/review-packet/*`) directories older than **24 hours** at
    startup using containment-safe workspace-rooted deletion (never following
    symlinks or Windows junctions/reparse points, preserving `239.010-T` /
    `8CD9213D` safety invariants).
  * `gsd mcp` (or a thin launcher shim invoked by `.mcp.json` on Windows) MUST
    execute from a shadow-copied binary under `.gsd/runtime/mcp-bin/` (keyed by
    binary SHA-256 or version+PID, with opportunistic cleanup of unlocked old
    shadow binaries on startup) so `<workspace>/.bin/gsd.exe` and root `gsd.exe`
    are **never file-locked** by active MCP stdio sessions during `go build`,
    `gsd install`, or `gsd update`.
* **R13. Orchestrator Routing Attestation (`P-013.5`) for Depth-1 Subagents**:
  `_Orchestrator` MUST pass a machine-verifiable routing attestation envelope
  (derived from `gsd routing resolve --workspace . --site <role> --json` plus
  explicit `operator_override_provenance` when the operator specifies a custom
  model/effort) to depth-1 `_Stage`, `_Ship`, and review subagents:
  * Depth-1 agents receiving a valid `_Orchestrator` routing attestation MUST
    record the attested route and proceed directly without falsely self-halting
    on model-mismatch checks or attempting nested subagent re-spawns.
  * Direct operator invocations (depth-0 without `_Orchestrator`) continue to
    run session-start dynamic `.gsd/config.yaml` reload and validation (`H6`).
* **R14. Full Template + Dogfood Parity Across Customer Workspaces**:
  Every workflow, script, CI, and review optimization in `R1`–`R13` MUST be
  delivered symmetrically across **both** product surfaces:
  1. **Universal & Stack-Pack Templates (`templates/**`)**:
     `templates/agents/_ship.agent.md.tmpl`,
     `templates/agents/_orchestrator.agent.md.tmpl`,
     `templates/skills/review/SKILL.md.tmpl`,
     `templates/skills/gsd-dark-mode/SKILL.md.tmpl`,
     `templates/skills/pr-lifecycle/SKILL.md.tmpl`,
     `templates/scripts/start.ps1.tmpl`,
     `templates/scripts/start.sh.tmpl`, and
     `templates/ci/ci.yml.tmpl` (using technology-agnostic variables and stack
     pack hooks so Go, TypeScript/Node, Python, Rust, and .NET customer
     workspaces inherit lean 3-core + conditional review, delta re-review,
     single pre-PR execution, and Windows MCP shadow-copying upon
     `gsd install-harness` / `auto-tune`).
  2. **GSD Dogfood Installed Mirrors**: `.github/agents/**`, `.github/skills/**`,
     `.github/workflows/ci.yml`, `start.ps1`, `start.sh`, and `.gsd/harness-manifest.yaml`
     verified clean by `gsd verify-workspace`.

## Success Criteria

* **Zero duplicate local full-suite runs**: A standard `_Ship` shipment executes
  `gsd workflow pre-pr --linux-ci` once for a converged code tree; subsequent
  closure/memory/audit commits reuse the passing tree-SHA receipt in `<2s`
  (`PRE_PR_RECEIPT_REUSED`) without re-running Go or WSL Linux tests.
* **Local pre-PR wall-clock cut by >=50% on localized shipments**: `gsd test-graph`
  runs impacted packages with `-count=1` on host + WSL Linux while zero-edge
  packages use content-addressed test cache, and heavy live-daemon tests
  (`TestKBDBDirectMCPStdioConformance`) run serialized (`-p 1`) without
  CPU-starvation timeouts.
* **Cloud CI runner budget preserved**: 100% of host and Linux cross-OS test
  failures continue to be caught locally before `git push` / `gh pr ready`.
* **Cycle 1 review cost/latency cut by ~60–70%**: Cycle 1 dispatches 3 Core
  Always-On reviewers (`Correctness`, `Security`, `rubber-duck` on cross-model
  anchor) + 0–2 deterministic diff-triggered specialists instead of 10 static
  personas, with zero loss on synthetic regression fixtures modeled on `251-S`
  defects (`U4`, `U7`, `U8`, `U11`, `U12`, `SourceKind` `P0`).
* **Cycle `2+` delta re-review completes in ~90s with 2 personas**: Fixing a
  3-file bug preserves prior `PASS` verdicts on the other 83 unchanged files,
  dispatching only the originating `FAIL` reviewer(s) + `rubber-duck` over
  `delta.diff` + touched files + direct callers.
* **Zero free-text `REVIEWER_ACK` or CRLF snapshot failures**:
  `gsd review prepare-packet` produces LF-normalized blobs and diffs in `<1s`,
  and reviewer verdicts validate via strict JSON schema (`ack_head_sha`,
  `c1_in_scope`, `findings[]`).
* **Zero sibling shared-file receipt invalidation**: Multi-task shipments
  modifying a shared file (`internal/deploy/deploy.go`) plus `P-021 C1` review
  fixes pass `gsd workflow` receipt verification without synthetic sync commits.
* **Zero cold checkpoint restarts on 0-edge flakes**: Simulated single-occurrence
  failure in a `0`-edge package recovers in-session via 1 isolated retry +
  automatic `P-021 C2` stash capture, while repeated or `>=1`-edge failures halt
  fail-closed.
* **Zero `.bin/gsd.exe` lock errors on Windows**: `go build -o .bin/gsd.exe` and
  `gsd update` succeed on Windows while an active `gsd mcp` stdio server is
  connected.
* **Customer workspace inheritance**: `gsd verify-workspace` and template
  rendering contract tests confirm parity across `templates/**` and GSD's
  installed `.github/**` surfaces.

## Scope Boundaries

### In Scope

* `gsd workflow pre-pr` tree-SHA receipt persistence, graph-selective `-count=1`
  orchestration (`gsd test-graph`), and serialized heavy-daemon test execution
* End-of-Ship and `gsd-dark-mode` review roster restructuring (Core Triad +
  deterministic diff-triggered specialists + phase-gated closure review +
  retirement of 3 redundant prose personas into deterministic CLI gates)
* `gsd review prepare-packet` CLI command, JSON reviewer verdict schema, and
  Cycle `2+` delta re-review non-invalidation semantics
* Optional read-only `git_diff` / `git_show_blob` MCP projections on `gsd mcp`
* Shipment-scoped shared-file task receipt lineage verification in
  `internal/cli/workflow_cmd.go`
* In-session `0`-edge package single-retry + `P-021 C2` stash capture
* `start.ps1` / `start.sh` 24h stale runtime temp pruning and Windows shadow-copy
  execution for `gsd mcp`
* `_Orchestrator` -> depth-1 subagent `P-013.5` routing attestation envelope
* Full template (`templates/**`) and GSD dogfood (`.github/**`, `start.{ps1,sh}`)
  parity

### Out of Scope

* Shifting cross-OS (`--linux-ci`) or full-suite verification from local pre-PR
  into cloud-only GitHub Actions runs (explicitly rejected)
* Removing End-of-Stage `plan-review` (`Architecture Strategist` and
  `Evidence Consistency Reviewer` remain active at Stage planning gates where
  their ROI is high)
* Weakening `P-011` foreign-file isolation, `P-021` scope discipline, or
  fail-closed verification on packages with `>= 1` `test-graph` edge
* Remediating the underlying pre-existing Windows race in Stash `8CD9213D` or
  `internal/session` `CloseHandle` behavior in Stash `14828FE4` (tracked as
  independent `DEFERRED SCOPE EXPANSION` items)
* Adding third-party TUI dependencies (`bubbletea`/`lipgloss`, tracked separately
  under Stash `3D6FA629`)

## Key Decisions

* **D1. Local-first cross-OS verification is non-negotiable**: We optimize local
  pre-PR speed via single execution, tree-SHA receipts, `test-graph` selective
  `-count=1`, and daemon test serialization rather than offloading failures to
  paid/slow GitHub Actions runners.
* **D2. Replace persona quantity with orthogonal signal + deterministic gates**:
  Three high-yield personas (`Correctness`, `Security`, cross-model
  `rubber-duck`) plus deterministic CLI gates outperform 10 overlapping prose
  personas in precision, latency, and convergence stability.
* **D3. Commit-addressed JSON verdicts over free-text prose ACKs**: Review state
  is keyed to `ack_head_sha` and structured JSON findings (`c1_in_scope`),
  enabling mathematically sound Cycle `2+` delta re-review without invalidating
  unchanged files.
* **D4. Shipment-lineage receipt continuity over single-commit freeze**: Task
  receipts attest completion at their task commit and compose cleanly across
  authorized sibling tasks and `P-021 C1` review fixes within the same shipment.
* **D5. Customer workspaces are first-class beneficiaries**: Every improvement
  ships in `templates/**` with stack-agnostic hooks alongside GSD's own `.github/**`
  dogfood installation.

## Assumptions

* WSL2 (on Windows hosts) or native Linux/container tooling remains available
  where `--linux-ci` is enforced locally; workspaces without `--linux-ci`
  configured still benefit from single-execution receipts and selective caching
  on their host OS.
* `gsd test-graph` provides conservative package/module reverse-dependency edges
  for Go today and falls back fail-closed to `-count=1` across all packages
  whenever graph resolution is unavailable or global build inputs (`go.mod`,
  lockfiles, CI scripts) change.
* Copying or hardlinking the `gsd(.exe)` binary (~20–40 MiB) into
  `.gsd/runtime/mcp-bin/` on `gsd mcp` startup adds `<50ms` overhead on Windows
  NVMe/SSD storage and cleanly releases all locks on `.bin/gsd.exe`.

## Outstanding Questions for Deliberation

### High-Leverage Design Choices for `deliberate`

1. **Shipment Sizing & Phasing Strategy**: Should `R1`–`R14` harvest into one
   cohesive multi-wave shipment or split into **2–3 sequential shipments**
   (e.g., **Wave/Shipment A**: `R7`–`R9` + `R4`–`R6` Lean Review & Packet CLI;
   **Wave/Shipment B**: `R1`–`R3` + `R10`–`R11` Pre-PR Receipt, `test-graph`
   Selective Caching, Daemon Lane & Shared-File Receipts; **Wave/Shipment C**:
   `R12`–`R14` Windows MCP Shadow-Copy, Temp Pruning, Routing Attestation &
   Full Template Rollout) so Shipment A immediately accelerates Reviews of
   Shipments B and C?
2. **Polyglot `test-graph` Contract in `templates/**`**: For non-Go customer
   workspaces (`node-ts`, `python`, `rust`, `dotnet`), which stack-native
   changed-target runners (`vitest --changed`, `jest --changedSince`,
   `cargo-nextest` / workspace graph, `pytest-testmon` or conservative full
   fallback) should map onto `R2`'s selective uncached vs. cached zero-edge
   contract?
3. **Heavy-Daemon Test Identification Mechanism (`R3`)**: Should serialized
   live-daemon tests be declared via a deterministic Go test-name prefix/tag
   (e.g., `TestLiveDaemon*` / `-run` partitioning inside `gsd workflow pre-pr`),
   a `.gsd/config.yaml` `verification.serialized_tests` list, or both?
4. **Windows `gsd mcp` Shadow-Copy Lifecycle (`R12`)**: Should `gsd mcp`
   self-reexec from `.gsd/runtime/mcp-bin/gsd-<sha256[:12]>.exe` transparently
   when `os.Executable()` resides under `.bin/` or repo root (requiring zero
   `.mcp.json` command path changes), or should `start.ps1` stage the shadow
   binary before client launch?
5. **Cycle `2+` Transitive Caller Depth (`R8`)**: Is 1-hop direct caller
   inclusion in `impact_neighborhood.json` sufficient when public function
   signatures are unchanged, expanding to full transitive reverse-dependencies
   only when exported signatures/types change in `delta.diff`?

## Handoff

This Product Specification captures operator-settled constraints (mandatory
local cross-OS pre-PR verification, 3-core + conditional review target, delta
re-review, receipt continuity, and Windows runtime hygiene) together with
structured architectural options ready for `_Stage` `deliberate` -> `impl-plan`
-> `plan-review` -> `harvest` after Shipment `251-S` closes.

**SPEC_HANDOFF_READY**: path
`docs/product-specs/2026-12-02-ship-velocity-local-cross-os-and-lean-review-requirements.md`;
`handoff_status: ready_for_deliberation`; companion stash entry linked via
`P-011` `COMPANION DOC:` token.
