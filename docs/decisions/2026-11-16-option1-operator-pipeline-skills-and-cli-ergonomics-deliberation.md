---
title: "Wave 1 (Option 1) Deliberation: Operator Pipeline Skills (/gsd-show-dag-queue, /gsd-dark-mode), gsd version Release Update Check, and Install/Orchestrator Drift Remediation"
description: "Stage deliberation synthesizing Wave 1 (Option 1) operator-requested pipeline skills (826368E0 /gsd-show-dag-queue and 4CBA8629 /gsd-dark-mode), gsd version release update reporting (00EAD67D), and 241-S install-harness/_orchestrator template-mirror remediation (60FD0764) into Feature 236-F / Shipment 243-S, plus P-021 C5/C6 unconditional duplicate scan and late-identifier reconciliation for 242-S follow-up F6580E6A."
topic: "How should gsd stage Wave 1 (Option 1) — first-class /gsd-show-dag-queue (826368E0) and /gsd-dark-mode (4CBA8629) skills and prompt shims, gsd version GitHub Release update status reporting (00EAD67D), and install-harness / _orchestrator template-mirror drift remediation (60FD0764) — into Feature 236-F / Shipment 243-S with strict width isolation (<=3 files per task, zero inter-task file overlap) and clean P-011 carry-forward handling?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-16"
source_stash:
  - "826368E0"
  - "4CBA8629"
  - "00EAD67D"
  - "60FD0764"
  - "50212CA6"
  - "8B30C0D7"
linked_artifacts:
  - "docs/plans/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan.md"
  - "docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md"
  - "docs/closure/241-S-234-F-post-merge-closure.md"
  - "docs/closure/runtime-verification-241-s-2026-11-14.md"
  - "docs/closure/242-S-235-F-post-merge-closure.md"
  - "docs/closure/runtime-verification-242-s-2026-11-15.md"
tags:
  - "gsd-show-dag-queue"
  - "gsd-dark-mode"
  - "version"
  - "install-harness"
  - "orchestrator"
  - "p-017"
  - "p-021"
---

# Wave 1 (Option 1) Deliberation: Operator Pipeline Skills (`/gsd-show-dag-queue`, `/gsd-dark-mode`), `gsd version` Release Update Check, and Install/Orchestrator Drift Remediation (`236-F` / `243-S`)

## 1. Context & Problem Frame

With Shipment `242-S` (`235-F`) merged (`PR #101`, merge commit `7698dd5dad16ca8a59effb1cf626d2af6ecab9cd`, `last_code_affecting_head` `8e244fec321fad2764452e2c121466a961f209e4`, reviewed feature head `85887e8e5f5c3cc9f0edcca057714ccb8b8a64b0`), closed (`docs/closure/242-S-235-F-post-merge-closure.md`, `closure_status: READY`, `compaction_status: done`), and archived (`archived_status: shipped`), the operator selected **Wave 1 / Option 1 (`Feature 236-F` / `Shipment 243-S`, wired with a `blocks` dependency on `242-S`)** under `DARK_MODE_ACTIVE` (`P-017`).

This release unit delivers four cohesive operator-facing pipeline and CLI improvements:

1. **`826368E0` (`high/feature`) — First-Class `/gsd-show-dag-queue` Skill & Prompt Shim**:
   Create `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl`, `.github/skills/gsd-show-dag-queue/SKILL.md`, `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl`, and `.github/prompts/gsd-show-dag-queue.prompt.md` (registered in `.gsd/harness-manifest.yaml`) implementing the operator's DAG-tracked, capability-oriented eligible-only pipeline readiness view (filtering out shipped, held, externally blocked, and obsolete items; organizing work into cohesive capability tracks mapping `-S`, `-DL`, `-F`, `-T`, and stash IDs with plain-language explanations; rendering DAG dependency and eligibility matrices; and presenting self-contained executive narrative choices per the Operator Choice Presentation Rule).
2. **`4CBA8629` (`high/feature`) — First-Class `/gsd-dark-mode` Skill & Prompt Shim**:
   Create `templates/skills/gsd-dark-mode/SKILL.md.tmpl`, `.github/skills/gsd-dark-mode/SKILL.md`, `templates/prompts/gsd-dark-mode.prompt.md.tmpl`, and `.github/prompts/gsd-dark-mode.prompt.md` (registered in `.gsd/harness-manifest.yaml`) codifying the end-to-end Stage & Ship dark-factory methodology (`P-017`), supporting both ordered shipment sequences (`[215-S -> 218-S]`, `215-S -> 178-S`) and explicit shipment sets (`[215-S, 178-S, 125-S]`), mandatory pre-PR multi-persona adversarial review (including `rubber-duck`), pre-authorized PR creation and merge approval, patient multi-round Copilot review polling, push-before-reply discipline, programmatic GraphQL thread resolution (`resolveReviewThread`), §1.6.1 `Copilot-Review-Body-Disposition: <review databaseId>` review-body disposition markers, AFK operator autonomy, and carry-forward commit handling for `.backlogit/stash.jsonl`, `.gsd/config.yaml` (legacy `.autoharness/config.yaml`), and operator-designated gitlinks.
3. **`00EAD67D` (`medium/feature`) — `gsd version` Second-Line Release Update Check**:
   Extend `gsd version` (`internal/version/version.go`, `internal/cli/cli.go`) to keep printing the current version number on the first line (preserving line-1 compatibility for `release.yml` and scripts) and print a second line reporting whether a newer release is available on GitHub Releases (`Update available: vX.Y.Z (run 'gsd update' to upgrade)`) or whether the user is on the current, stable version (`You are on the current stable version (vX.Y.Z).`), with `--no-update-check` / `GSD_NO_UPDATE_CHECK` and `--release-url` / `GSD_RELEASE_URL` flags/env guards and graceful non-failing behavior when offline or unreachable.
4. **`60FD0764` (`low/task`, `241-S` Deferred Scope Expansion) — `install-harness` & `_orchestrator` Template/Mirror Remediation**:
   Repair the pre-existing Config Write-Back Variables table split at `.github/skills/install-harness/SKILL.md:513` (and document `1.4.0` `chain`/`unavailable_*` in Step 3.4 alongside `gsd-show-dag-queue` and `gsd-dark-mode` registration in Primitive 4 / Step 2.5 / Step 2.7), sync `.github/agents/_orchestrator.agent.md:9-10` frontmatter routes and Model Routing prose to `.gsd/config.yaml` (`gemini-4-argon` / `google` / `high` / `long_context`), and fix `orchestrator.agent.md.tmpl` naming at `templates/agents/_orchestrator.agent.md.tmpl:116,589` (to `_orchestrator.agent.md.tmpl`, matching `.github/agents/_orchestrator.agent.md`).

---

## 2. `grill-me` Phase 0 / `DARK_MODE_ACTIVE` Crystallized Intent Block

Per `_stage.agent.md` Step 2 and `skills/grill-me/SKILL.md` Phase 0 (`dark_factory: true` under `DARK_MODE_ACTIVE`), Stage grounded all repository facts first and crystallized intent without stalling on interactive prompts (`GRILL_ME_INTENT_CRYSTALLIZED`, `mode: dark_factory_assumed`):

* **Outcome**: Deliver `/gsd-show-dag-queue` and `/gsd-dark-mode` skills + prompt shims, `gsd version` second-line update status reporting, and `60FD0764` `install-harness`/`_orchestrator` parity in 8 width-isolated tasks (`236.001-T`..`236.008-T`, `<= 3` files per task, zero inter-task file overlap).
* **Boundaries**:
  - *In Scope*: `internal/version/{version.go,version_test.go}`, `internal/cli/{cli.go,cli_test.go}`, `.github/workflows/release.yml`, `templates/skills/{gsd-show-dag-queue,gsd-dark-mode}/SKILL.md.tmpl`, `.github/skills/{gsd-show-dag-queue,gsd-dark-mode}/SKILL.md`, `templates/prompts/{gsd-show-dag-queue,gsd-dark-mode}.prompt.md.tmpl`, `.github/prompts/{gsd-show-dag-queue,gsd-dark-mode}.prompt.md`, `.github/skills/install-harness/SKILL.md`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go`, and `internal/verifyworkspace/skillrefs_test.go`.
  - *Out of Scope*: Modifying schemas under `schemas/` or listing dirty `references/*` submodule gitlinks in any task's `## File Budget`.
* **Settled Design-Tree Decisions**:

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| `D1` | How should `gsd version` compare the installed version against GitHub Releases without breaking offline callers, `release.yml`, or `TestCLIBasicCommands`? | Export `FormatUpdateStatus(currentVer, latestTag string) string` in `internal/version/version.go` (using `bundle.NormalizeSemver`, `bundle.IsValidSemver`, and `bundle.CompareSemver`), implement `runVersion` in `internal/cli/cli.go` using an injectable `resolveVersionReleaseTagFunc` (defaulting to `deploy.ResolveReleaseTag`) with a bounded `3s` context timeout, `--no-update-check` / `GSD_NO_UPDATE_CHECK` and `--release-url` / `GSD_RELEASE_URL` support, and silent line-1-only fallback on probe error, set `GSD_NO_UPDATE_CHECK=1` in `init()` in `internal/cli/cli_test.go` for package-wide hermetic test defaults, and update `.github/workflows/release.yml:39` to invoke `go run ./cmd/gsd version --no-update-check`. | `repo-fact` / `operator` | Reuses `deploy.ResolveReleaseTag` and `bundle.CompareSemver` with zero new HTTP dependencies, keeps `release.yml` single-line tag validation intact, and preserves exit `0` when offline. |
| `D2` | How should `/gsd-show-dag-queue` be structured across skills, prompts, and templates? | Author `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` + `.github/skills/gsd-show-dag-queue/SKILL.md` (`037-DL` skill frontmatter, zero routing keys, single H1 `# GSD Show DAG Queue`) and prompt shim `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl` + `.github/prompts/gsd-show-dag-queue.prompt.md` (`agent: Orchestrator`). | `operator` | Matches the established `grill-me` and `feature-flow-*` skill/prompt shim architecture and `verify-workspace` render parity contract. |
| `D3` | How should `/gsd-dark-mode` coexist with `/feature-flow-dark` and `P-017`? | Author `templates/skills/gsd-dark-mode/SKILL.md.tmpl` + `.github/skills/gsd-dark-mode/SKILL.md` and `templates/prompts/gsd-dark-mode.prompt.md.tmpl` + `.github/prompts/gsd-dark-mode.prompt.md` as the comprehensive operational skill and prompt entrypoint for `P-017` dark-factory execution, accepting `shipments` as an ordered sequence (`[215-S -> 218-S]`) or set (`[215-S, 178-S, 125-S]`) while preserving `/feature-flow-dark` backward compatibility. | `operator` | Codifies every operational requirement in `4CBA8629` without breaking existing `P-017` tests on `feature-flow-dark.prompt.md`. |
| `D4` | How should `60FD0764` repair `install-harness/SKILL.md` and `_orchestrator.agent.md(.tmpl)`? | Move the 5 orphaned table rows (`{{BROWSER_CLI}}`..`{{HARNESS_OVERRIDES_YAML}}`) at `.github/skills/install-harness/SKILL.md:513` back into the **Config Write-Back Variables** table before the resolution prose paragraphs, document the `1.4.0` `chain`/`unavailable_*` variables in Step 3.4, fix `orchestrator.agent.md.tmpl` -> `_orchestrator.agent.md.tmpl` at `templates/agents/_orchestrator.agent.md.tmpl:116,589`, and sync `.github/agents/_orchestrator.agent.md` frontmatter routes (`gemini-4-argon` / `google` / `high` / `long_context`), Model Routing prose, and provenance footer. | `repo-fact` / `operator` | Closes all three defects captured in `60FD0764` in one cohesive 3-file unit (`236.007-T`). |
| `D5` | How do we prevent inter-task file overlap on `.gsd/harness-manifest.yaml` and keep `verifyworkspace` count tests green? | Sequence `236.001-T` and `236.002-T` (`harness-surface:harness-architect` Go tasks) first while skill/manifest counts are still `30`/`101`; execute `236.003-T`..`236.007-T` (`non-docs harness-surface:none`) next; and dedicate final task `236.008-T` (`3` files: `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go`, `internal/verifyworkspace/skillrefs_test.go`) to registering the 4 new artifacts, refreshing the 2 modified checksums, and updating the count assertions (`len(names): 30 -> 32`, `len(all): 34 -> 36`, `len(rend): 89 -> 93`, `len(arts): 101 -> 105`). | `repo-fact` | Ensures `<= 3` files per task, zero inter-task file overlap across all 8 tasks, and `PASS` on both `go test ./...` and `gsd verify-workspace`. |
| `D6` | How must `Ship` handle the operator's carry-forward directive for `.backlogit/stash.jsonl` and `references/*` submodule gitlinks, and the `8B30C0D7` CI remediation on `docs/closure/242-S-235-F-post-merge-closure.md:244`? | Exclude `references/*` from all task `## File Budget` lists (preventing `FOREIGN_FILE_OVERLAP` against `.gsd/worktree-baseline.json` `ForeignPaths` at `pre_claim`), instruct `Ship` to commit `.backlogit/stash.jsonl` and `references/{awesome-agent-skills,awesome-copilot,hve-core,tokenmasterx}` directly onto the `243-S` feature branch after leaf task execution completes and before pre-PR review / PR creation, and authorize `Ship` during `243-S` CI remediation (`fix-ci` on PR #104) to replace `` `O_CREATE|O_EXCL` `` with `` `O_CREATE` / `O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` (the Follow-ups table row for `F6580E6A`) so `go test -count=1 ./...` (`TestDOC01ZeroFindingsOnCurrentRepository`) and `gsd gate pre-review --base main --json` (`DOC-01`) pass with `0` findings as required by `236.008-T` Acceptance Criterion 2. | `operator` / `repo-fact` | Preserves `P-011` Two-Part Clean-Tree Contract (`internal/gates/worktree.go` `EvaluatePathIntersectionOwnership`) while honoring the operator's explicit carry-forward instruction and resolving the `DOC-01` table-pipe CI failure on `F6580E6A`'s closure follow-up row. |

---

## 3. P-021 C5/C6 Triage: Unconditional Duplicate Detection (A) & Late-Identifier Reconciliation (B)

Per `_stage.agent.md` Step 1 (`Deferred-Expansion Triage Obligations`, P-021 C5/C6), Stage executed both mandatory obligations across all scoped entries (`826368E0`, `4CBA8629`, `00EAD67D`, `60FD0764`), the `242-S` follow-up entry (`F6580E6A`), and the two `243-S` Stage-handback remediation entries (`50212CA6`, `8B30C0D7`):

### 3.1 Obligation (A): Unconditional Duplicate Scan Outcome (`CLEAN DUPLICATE SCAN`)

Stage scanned all **342 active entries** in `.backlogit/stash.jsonl` and all **181 archived entries** in `.backlogit/archive/stash.jsonl` (**523 total stash records** at initial intake, and **343 active + 185 archived = 528 total stash records** at Stage-handback remediation for `50212CA6` and `8B30C0D7`). Every entry in scope (`826368E0`, `4CBA8629`, `00EAD67D`, `60FD0764`, `50212CA6`, `8B30C0D7`) and `F6580E6A` is a unique item with **zero duplicates found (`CLEAN DUPLICATE SCAN`)**:

| Stash ID | Kind / Priority | Nearest Neighbor(s) Examined | Duplicate Scan Outcome & Discrimination |
|---|---|---|---|
| `826368E0` | `feature` / `high` | None in active or archived stash (`0` other hits for `show-dag-queue`, `dag-queue`, `eligible-only stash`) | **CLEAN DUPLICATE SCAN** — Unique operator intake requesting the first-class `/gsd-show-dag-queue` skill and prompt shim. Consumed & archived in `243-S`. |
| `4CBA8629` | `feature` / `high` | `967F9DC1` (active, manifest checksums), `635D7BAC` (archived in `229-S`, P-017 policy preflight prose) | **CLEAN DUPLICATE SCAN** — `4CBA8629` is the unique operator intake requesting the first-class `/gsd-dark-mode` skill and prompt shim supporting ordered sequences/sets (`[215-S -> 218-S]`, `[215-S, 178-S, 125-S]`), `rubber-duck` pre-PR review, multi-round Copilot review polling, and carry-forward handling; `635D7BAC` was a policy prose parity item archived in `229-S`. Consumed & archived in `243-S`. |
| `00EAD67D` | `feature` / `medium` | `4EC89C20` (active, legacy Python editable-install metadata warning from `224-S`) | **CLEAN DUPLICATE SCAN** — `00EAD67D` extends the Go `gsd version` command to report GitHub Release update availability on line 2; `4EC89C20` was an older Python editable-install metadata note. Consumed & archived in `243-S`. |
| `60FD0764` | `task` / `low` | `46D31390` (archived in `241-S`) | **CLEAN DUPLICATE SCAN** — `60FD0764` specifically covers the pre-existing `install-harness/SKILL.md:513` Config Write-Back Variables table split, `_orchestrator.agent.md:9-10` frontmatter route sync, and `templates/agents/_orchestrator.agent.md.tmpl:116,589` footer naming deferred from `241-S`. Consumed & archived in `243-S`. |
| `F6580E6A` | `bug` / `medium` | `9CAC4404` (active, `internal/shipmentclose/` supervisor termination P3), `48FCA1E1` & `7B41454B` (archived in `236-S`) | **CLEAN DUPLICATE SCAN** — `F6580E6A` specifically targets dead-PID (`IsProcessAlive`) stale-lock recovery and `owner_digest` release verification in `acquireSharedFileLock` (`internal/ops/caswrite.go:151`) and `acquireFinalizeLock` / `finalizeLockHandle.release` (`internal/checkpoint/finalize.go:529,562`). Retained **ACTIVE** in `.backlogit/stash.jsonl` for Wave 2 / Option 2 (`244-S`). |
| `50212CA6` | `task` / `low` | `89D1C522` (archived in `241-S`, `240-S` plan frontmatter metadata drift) | **CLEAN DUPLICATE SCAN** — `50212CA6` specifically targets `243-S` (`236-F`) Stage-owned planning data-currency (`plan_review_cycles: 1 -> 2` and `.github/skills/install-harness/SKILL.md:577 (post-edit :622)` citations in `docs/plans/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan.md` and `docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md`). Remediated in place by Stage, consumed, and archived in `243-S`. |
| `8B30C0D7` | `bug` / `high` | `F6580E6A` (active, `caswrite.go`/`finalize.go` stale-lock recovery), `9111AF8C` (active, `230-S` cascade-close security follow-ups) | **CLEAN DUPLICATE SCAN** — `8B30C0D7` specifically targets the unescaped pipe inside `` `O_CREATE|O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` (the 3-column Follow-ups Markdown table row for `F6580E6A`), which causes `TestDOC01ZeroFindingsOnCurrentRepository` and `DOC-01` to report a table-column-count mismatch in PR #104 CI. Consumed & archived in `243-S` by authorizing `Ship` to replace `` `O_CREATE|O_EXCL` `` with `` `O_CREATE` / `O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` during `243-S` `fix-ci`. |

### 3.2 Obligation (B): Mandatory Late-Identifier Reconciliation Outcome

Stage verified `60FD0764`'s reconciled `241-S` source refs, recovered `F6580E6A`'s late identifiers from `docs/closure/242-S-235-F-post-merge-closure.md` and `docs/closure/runtime-verification-242-s-2026-11-15.md` (updating `F6580E6A` in place via `.\.bin\backlogit.exe --cwd C:\Source\GitHub\GSD --no-update-check stash edit F6580E6A --text <updated_text> --jsonrpc`), and reconciled `50212CA6` and `8B30C0D7` (`pr=#104`, `thread=N/A`, `DISCOVERY-STATUS: RECONCILED`) before archiving them in `243-S`:

| Stash ID | Originating Shipment | Late Identifiers Reconciled in `.backlogit/stash.jsonl` / `.backlogit/archive/stash.jsonl` | Disposition |
|---|---|---|---|
| `60FD0764` | `241-S` (`234-F`, `234.007-T`) | `pr=#98` (merge commit `c2f5f55bbe5fe8c94383a527df779a51beacc038`, `last_code_affecting_head` `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`, reviewed feature head `ee9bc12a45de526721bb73c2bf9d52472899de8a`, closure `docs/closure/241-S-234-F-post-merge-closure.md`, runtime evidence `docs/closure/runtime-verification-241-s-2026-11-14.md`), `thread=N/A (captured during pre-PR local review)`, `DISCOVERY-STATUS: RECONCILED` | Consumed in `243-S` (`236.007-T` & `236.008-T`) and archived at Step 5.6. |
| `F6580E6A` | `242-S` (`235-F`, `235.006-T`, `235.008-T`) | `pr=#101` (merge commit `7698dd5dad16ca8a59effb1cf626d2af6ecab9cd`, `last_code_affecting_head` `8e244fec321fad2764452e2c121466a961f209e4`, reviewed feature head `85887e8e5f5c3cc9f0edcca057714ccb8b8a64b0`, closure `docs/closure/242-S-235-F-post-merge-closure.md`, runtime evidence `docs/closure/runtime-verification-242-s-2026-11-15.md`), `thread=N/A (captured during pre-PR local review)`, `DISCOVERY-STATUS: RECONCILED` | Reconciled in place and retained **ACTIVE** in `.backlogit/stash.jsonl` for Wave 2 / Option 2 (`244-S`). |
| `50212CA6` | `243-S` (`236-F`, `236.007-T`) | `pr=#104` (branch `feat/wave-1-option-1-operator-pipeline-skills-gsd-sho`), `thread=N/A (pre-PR local review)`, `DISCOVERY-STATUS: RECONCILED` | Remediated in place by Stage (`plan_review_cycles: 2` and `.github/skills/install-harness/SKILL.md:577 (post-edit :622)` citations in `docs/plans/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan.md` and `docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md`) and archived at Step 5.6. |
| `8B30C0D7` | `243-S` (`236-F`, `236.008-T`) | `pr=#104` (branch `feat/wave-1-option-1-operator-pipeline-skills-gsd-sho`, `242-S` closure `docs/closure/242-S-235-F-post-merge-closure.md:244`), `thread=N/A (pre-PR local review / CI test job)`, `DISCOVERY-STATUS: RECONCILED` | Consumed in `243-S` by authorizing `Ship` to replace `` `O_CREATE|O_EXCL` `` with `` `O_CREATE` / `O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` during `243-S` CI remediation (`fix-ci`) and archived at Step 5.6. |

---

## 4. Technical Design & Options Analysis

### 4.1 `D1`: `gsd version` Second-Line Release Update Check (`00EAD67D`)

* **Problem**: `gsd version` (`internal/cli/cli.go:404–406`) currently prints `version.Version` (`1.6.0`) and exits `0`. The operator requested (`00EAD67D`) that `gsd version` report on a second line after the version number whether a newer version is available on GitHub Releases or whether the user is on the current, stable version.
* **Design**:
  1. **`internal/version/version.go` (`236.001-T`)**:
     Add `FormatUpdateStatus(currentVer, latestTag string) string`:
     - Normalize both `currentVer` and `latestTag` with `bundle.NormalizeSemver` and validate both with `bundle.IsValidSemver`. If either is invalid or empty, return `""`.
     - Compare `bundle.CompareSemver(latestTag, currentVer)`:
       * If `> 0` (remote release tag is strictly newer than installed `currentVer`): return `fmt.Sprintf("Update available: v%s (run 'gsd update' to upgrade)", lat)`.
       * If `<= 0` (installed `currentVer` is equal to or newer than `latestTag`): return `fmt.Sprintf("You are on the current stable version (v%s).", cur)`.
  2. **`internal/cli/cli.go` (`236.002-T`)**:
     - Add package-level injectable seam `var resolveVersionReleaseTagFunc = deploy.ResolveReleaseTag` and `const defaultVersionCheckTimeout = 3 * time.Second`.
     - Replace the inline `case "version":` block with `return runVersion(rest, stdout, stderr)`.
     - `runVersion(args []string, stdout, stderr io.Writer) int` accepts:
       * `--no-update-check` (boolean flag)
       * `--release-url <url>` / `--release-url=<url>` (rejecting missing or option-like `-...` values with exit `2`)
       * `-h` / `--help` / `help` (prints `Usage` to `stdout` and returns `0`)
       * Any unknown flag or unexpected positional argument writes an error to `stderr` and returns exit `2`.
     - Environment guards:
       * When `GSD_NO_UPDATE_CHECK` is truthy (`1`, `true`, `yes` case-insensitively), skip the network check.
       * When `--release-url` is not passed and `GSD_RELEASE_URL` is non-empty, use `GSD_RELEASE_URL`.
     - Execution:
       * Always write line 1 first: `writeln(stdout, version.Version)`.
       * When update check is enabled, create `ctx, cancel := context.WithTimeout(context.Background(), defaultVersionCheckTimeout); defer cancel()`, call `tag, _, err := resolveVersionReleaseTagFunc(ctx, releaseURL)`, and if `err == nil`, format `msg := version.FormatUpdateStatus(version.Version, tag)` and write `writeln(stdout, msg)` when `msg != ""`.
       * If `resolveVersionReleaseTagFunc` returns an error (offline, DNS failure, timeout, HTTP 404/5xx), fail open gracefully: write nothing to `stderr`, omit line 2, and return exit `0`.

### 4.2 `D2`: First-Class `/gsd-show-dag-queue` Skill & Prompt Shim (`826368E0`)

* **Design (`236.003-T` & `236.004-T`)**:
  - `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` and `.github/skills/gsd-show-dag-queue/SKILL.md` carry valid `037-DL` skill frontmatter (`name: gsd-show-dag-queue`, `description`, `argument-hint`, zero routing/tier keys) and a single H1 `# GSD Show DAG Queue`.
  - The skill codifies a 5-step workflow:
    1. **Step 0 — Backlog Index Sync & Readiness Probes**: For `backlogit` workspaces, run `backlogit sync` / `backlogit_sync_index`, inspect active stash (`{{BACKLOG_DIRECTORY}}/stash.jsonl`) and queued/active shipments (`{{BACKLOG_DIRECTORY}}/queue/`), run `gsd gate dag-readiness --json` and read-only `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json`, and check `{{DOCS_CLOSURE}}/*.md` for any open (`satisfied: false`) `READY_WITH_CONDITIONS` predecessor conditions. For stashless adapters (including `backlog-md`), state explicitly that no stash scan applies and scan all work items across the adapter's configured item sources (`{{BACKLOG_DIRECTORY}}/`) with the same DAG dependency and hold propagation (matching Orchestrator Step 0 `2a-hold`).
    2. **Step 1 — Eligible-Only Filtering**: Strictly exclude already-shipped/archived items, operator-held items (`HOLD` / `207-S` / `039-DL`), items blocked on external/unverified prerequisites, and obsolete/superseded items. Partition eligible work into **Immediate DAG Roots** and **Downstream Sequenced Units**.
    3. **Step 2 — Capability-Oriented Feature/Outcome Table**: Present eligible stash and queue items from the perspective of cohesive **features or capability sets that deliver a useful outcome**, mapping Shipments (`-S`), Deliberations (`-DL`), Features (`-F`), Tasks (`-T`), and Stash IDs with plain-language explanations.
    4. **Step 3 — DAG Dependency & Wave Matrices**: Render the **Shipment & Stash DAG Dependency Matrix** (`blocks` edges, predecessor provenance, `pre_claim` eligibility, and downstream unlocked units) and the **Capability Wave Matrix** (Wave 1 immediate roots vs. Wave 2+ sequenced units).
    5. **Step 4 — Executive Narrative & Self-Contained Operator Options**: Provide a clear narrative and recommended target options (`Option 1`, `Option 2`, ...) conforming to the **Operator Choice Presentation Rule**.
  - `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl` and `.github/prompts/gsd-show-dag-queue.prompt.md` provide the `/gsd-show-dag-queue` slash-command prompt shim (`agent: Orchestrator`).

### 4.3 `D3`: First-Class `/gsd-dark-mode` Skill & Prompt Shim (`4CBA8629`)

* **Design (`236.005-T` & `236.006-T`)**:
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl` and `.github/skills/gsd-dark-mode/SKILL.md` carry valid `037-DL` skill frontmatter (`name: gsd-dark-mode`, `description`, `argument-hint`, zero routing/tier keys) and a single H1 `# GSD Dark Mode`.
  - The skill codifies the complete `P-017` Stage & Ship dark-factory methodology:
    1. **`shipments` Argument Parsing & Sequence Honor Contract**: Accept both ordered sequences (`[215-S -> 218-S]`, `215-S -> 178-S`, `215-S → 178-S`) and sets (`[215-S, 178-S, 125-S]`), honoring the operator-supplied sequence order as the execution cursor while verifying DAG `blocks` edges and running the read-only scope-head activation preflight (`gsd gate pipeline-topology --mode agent --shipment {head_id} --phase pre_claim --json`) before recording `DARK_MODE_ACTIVE`, `DARK_MODE_START`, and `DARK_MODE_SCOPE`.
    2. **AFK Operator Autonomy & Stop Conditions (`P-017`, `P-021`)**: Continue autonomously across Stage and Ship until all scoped work completes or an unsafe/ambiguous stop condition triggers `DARK_MODE_HALTED`; use sound, well-reasoned engineering judgment for routine coordination while the operator is AFK; capture out-of-scope findings via `P-021 C2` (`DEFERRED SCOPE EXPANSION`) without interrupting the run; and respect the per-closure destructive `cascade-close` approval rule.
    3. **Mandatory Pre-PR Multi-Persona Adversarial Review + `rubber-duck`**: Require multi-persona adversarial review **including `rubber-duck`** (`Correctness Reviewer`, `Security Reviewer`, `Concurrency Reviewer`, `Evidence Consistency Reviewer`, `Architecture Strategist`, `Maintainability Reviewer`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Template Integrity Reviewer`, and `rubber-duck`) on all deliberations/plans and code before opening a PR (`P0=0, P1=0`, `LOCAL_REVIEW_READY`, Pre-Readiness Documentation Consistency Audit, and full build/test/lint/gate pass).
    4. **Pre-Authorized PR Creation, Patient Multi-Round Copilot Review Polling, Push-Before-Reply & GraphQL Thread Resolution (`P-009`, `P-014`, `P-018`)**: Open PRs and approve merges under `merge_approval_pre_authorized: true`; wait patiently for Copilot reviews across multiple comment iterations; fix, commit, and **push** before replying (`addPullRequestReviewThreadReply`) and programmatically resolving each thread via `gh api graphql` (`resolveReviewThread`); post §1.6.1 `Copilot-Review-Body-Disposition: <review databaseId>` markers for review-body findings; re-verify `gsd gate copilot-review` (`status: "PASS"`, `SATISFIED` / `NOT_APPLICABLE`) and `headRefOid`; and merge via `--merge` (`P-009`).
    5. **Carry-Forward Commit Handling (`P-011`)**: Document explicit carry-forward commit handling for `.backlogit/stash.jsonl`, `.gsd/config.yaml` (and legacy `.autoharness/config.yaml`), and operator-designated gitlinks/companion docs into the next feature branch without triggering `FOREIGN_FILE_OVERLAP` on `.gsd/worktree-baseline.json` `ForeignPaths`.
  - `templates/prompts/gsd-dark-mode.prompt.md.tmpl` and `.github/prompts/gsd-dark-mode.prompt.md` provide the `/gsd-dark-mode` slash-command prompt shim (`agent: Orchestrator`).

### 4.4 `D4`: `60FD0764` Remediation & `D5` Width-Isolated 8-Task Decomposition

To guarantee **`<= 3` files per task** and **zero inter-task file overlap** across `236-F`, the 19 touched files are partitioned into 8 strictly disjoint tasks:

1. `236.001-T` (`U1`, 2 files, `harness-surface:harness-architect`): `internal/version/version.go`, `internal/version/version_test.go`
2. `236.002-T` (`U2`, 3 files, `harness-surface:harness-architect`, depends on `236.001-T`): `internal/cli/cli.go`, `internal/cli/cli_test.go`, `.github/workflows/release.yml`
3. `236.003-T` (`U3`, 2 files, `harness-surface:none`, depends on `236.002-T`): `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl`, `.github/skills/gsd-show-dag-queue/SKILL.md`
4. `236.004-T` (`U4`, 2 files, `harness-surface:none`, depends on `236.003-T`): `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl`, `.github/prompts/gsd-show-dag-queue.prompt.md`
5. `236.005-T` (`U5`, 2 files, `harness-surface:none`, depends on `236.002-T`): `templates/skills/gsd-dark-mode/SKILL.md.tmpl`, `.github/skills/gsd-dark-mode/SKILL.md`
6. `236.006-T` (`U6`, 2 files, `harness-surface:none`, depends on `236.005-T`): `templates/prompts/gsd-dark-mode.prompt.md.tmpl`, `.github/prompts/gsd-dark-mode.prompt.md`
7. `236.007-T` (`U7`, 3 files, `harness-surface:none`, depends on `236.004-T`, `236.006-T`): `.github/skills/install-harness/SKILL.md`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`
8. `236.008-T` (`U8`, 3 files, `harness-surface:none`, depends on `236.007-T`): `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go`, `internal/verifyworkspace/skillrefs_test.go`

### 4.5 `D6`: Operator Carry-Forward Directive for `Ship` (`243-S` Feature Branch)

Per the operator's directive:
* *"Carry the changes to `@.backlogit\stash.jsonl` into the next feature branch and commit into that branch."*
* *"Carry also the `@references\` updates into the next feature branch and commit into that branch."*
* **Critical Topology Gate Rule & `8B30C0D7` CI Remediation Authorization**: The 4 modified submodule gitlinks (`references/awesome-agent-skills`, `references/awesome-copilot`, `references/hve-core`, `references/tokenmasterx`) are pre-existing operator modifications captured in `.gsd/worktree-baseline.json` (`ForeignPaths`) at `pre_claim --capture-baseline` time. None of those 4 `references/*` paths is listed in any task's `## File Budget` in `236-F` (listing them would cause `EvaluatePathIntersectionOwnership` in `internal/gates/worktree.go` to fail closed with `FOREIGN_FILE_OVERLAP`). During Ship Step 1d's automatic pre-claim carry-forward commit (`chore(backlog): carry forward pre-claim backlog state`), Ship stages ONLY `details.carry_forward_paths` and never stages `details.foreign_excluded_paths` (`_ship.agent.md` line 251). Then, after leaf task execution (`236.001-T`..`236.008-T`) and all per-task `leaf-diff` checks complete (and before Step 3 pre-PR review / PR creation), the operator's explicit activation-prompt directive authorizes a standalone post-task gitlink update commit on the `243-S` feature branch for `references/{awesome-agent-skills,awesome-copilot,hve-core,tokenmasterx}` (matching the `238-S` `f4a7f3ff6392c8d4111266d7f78abe977fa197e0` precedent documented in `docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md` §2.1). Additionally, per Stage-handback remediation of `8B30C0D7` (where `docs/closure/242-S-235-F-post-merge-closure.md:244` — the Follow-ups table row for `F6580E6A` triaged and reconciled in §3.1/§3.2 above — contains an unescaped pipe inside `` `O_CREATE|O_EXCL` `` in a 3-column Markdown table causing `TestDOC01ZeroFindingsOnCurrentRepository` to fail in PR #104 CI), `Ship` is explicitly authorized to replace `` `O_CREATE|O_EXCL` `` with `` `O_CREATE` / `O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` as part of `243-S` CI remediation (`fix-ci`) so `go test -count=1 ./...` and `gsd gate pre-review --base main --json` (`DOC-01`) pass with `0` findings as required by `236.008-T` Acceptance Criterion 2.
