---
title: "Wave 1 (Option 1) Implementation Plan: Operator Pipeline Skills (/gsd-show-dag-queue, /gsd-dark-mode), gsd version Release Update Check, and Install/Orchestrator Drift Remediation"
description: "Implementation plan for Feature 236-F / Shipment 243-S harvesting Wave 1 (Option 1) stash entries 826368E0, 4CBA8629, 00EAD67D, and 60FD0764 into 8 width-isolated tasks (<=3 files per task, zero inter-task file overlap, size: S)."
doc_type: guide
source: docs/plans/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan.md
date: "2026-11-16"
plan_id: "option1-operator-pipeline-skills-and-cli-ergonomics"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "236-F"
shipment_id: "243-S"
deliberation_path: "docs/decisions/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-deliberation.md"
stash_entries:
  - "826368E0"
  - "4CBA8629"
  - "00EAD67D"
  - "60FD0764"
  - "50212CA6"
  - "8B30C0D7"
compound_refs:
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md"
  - "docs/compound/2026-10-12-requesting-copilot-review-via-graphql-bot-id.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from Wave 1 (Option 1) stash entries 826368E0, 4CBA8629, 00EAD67D, and 60FD0764 and deliberation docs/decisions/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-deliberation.md"
  - "review attempt 1: FAIL (plan revision 1) -> docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md"
  - "revised to revision 2 addressing multi-persona + rubber-duck pass 1 findings: (1) added .github/workflows/release.yml to U2 (236.002-T, 3 files: internal/cli/cli.go, internal/cli/cli_test.go, .github/workflows/release.yml) updating release.yml:39 to invoke 'go run ./cmd/gsd version --no-update-check' and setting GSD_NO_UPDATE_CHECK=1 in init() inside internal/cli/cli_test.go so all package cli_test tests (including TestExistingCommandsUnchanged in op_test.go) stay 100% hermetic; (2) updated §1.6.1 disposition marker syntax in R-DARK-MODE-SKILL, U5 (236.005-T), U6 (236.006-T), and H3 to the canonical plain-text Copilot-Review-Body-Disposition: <review databaseId> and gate verdict status: \"PASS\" (SATISFIED / NOT_APPLICABLE); (3) extended U3 (236.003-T) to specify adapter-aware behavior for both backlogit and stashless adapters (backlog-md), and extended U7 (236.007-T) to sync all 4 route sites (frontmatter lines 9-10, Step 1 item 2 line 255, Step 2 item 3 line 305, and Model Routing lines 352-354) plus User-Facing Workflow Wrappers in .github/agents/_orchestrator.agent.md and replace the stale 'all 14 remaining template skills' phrase in .github/skills/install-harness/SKILL.md:577 (post-edit :622); (4) added STATUS_ACTIVE: \"active\" to variables_used in .gsd/harness-manifest.yaml in U8 (236.008-T), documented _ship.agent.md Step 2 item 4 non-docs harness-surface:none verification sequencing in H2, and clarified post-task operator-authorized gitlink commit custody in H4; and (5) normalized with bundle.NormalizeSemver before bundle.IsValidSemver in FormatUpdateStatus (U1) and rejected empty/duplicate --release-url flags in runVersion (U2)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md"
  - "stage-handback remediation (50212CA6, 8B30C0D7): updated plan_review_cycles to 2, updated install-harness/SKILL.md:577 citations to cite :577 (pre-edit) / :622 (post-edit after adding the new skill rows in 236.007-T), and authorized Ship to replace `O_CREATE|O_EXCL` with `O_CREATE` / `O_EXCL` at docs/closure/242-S-235-F-post-merge-closure.md:244 during 243-S CI remediation (fix-ci) so TestDOC01ZeroFindingsOnCurrentRepository and DOC-01 pass with 0 findings"
review_manifest: docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md
---

# Implementation Plan: Operator Pipeline Skills (`/gsd-show-dag-queue`, `/gsd-dark-mode`), `gsd version` Release Update Check, and Install/Orchestrator Drift Remediation (`236-F` / `243-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `236-F` (Shipment `243-S`, wired with a `blocks` dependency on `242-S`), delivering the four Wave 1 (Option 1) operator-facing improvements deliberated in `docs/decisions/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-deliberation.md`. All four initial scoped stash entries (`826368E0`, `4CBA8629`, `00EAD67D`, `60FD0764`) plus the two Stage-handback remediation entries (`50212CA6`, `8B30C0D7`) are consumed and archived in `243-S`, while the reconciled `242-S` follow-up `F6580E6A` remains active in `.backlogit/stash.jsonl` for Wave 2 / Option 2 (`244-S`).

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-VERSION-CMP` | `00EAD67D` (`D1`) | Export `FormatUpdateStatus(currentVer, latestTag string) string` in `internal/version/version.go` (calling `bundle.NormalizeSemver` first, then `bundle.IsValidSemver` and `bundle.CompareSemver` to return `"Update available: v<ver> (run 'gsd update' to upgrade)"` when `latestTag > currentVer`, `"You are on the current stable version (v<cur>)."` when `latestTag <= currentVer`, and `""` when either input is empty or invalid semver), tested in `internal/version/version_test.go`. | `U1` (`236.001-T`) |
| `R-VERSION-CLI` | `00EAD67D` (`D1`) | Extend `gsd version` in `internal/cli/cli.go`, `internal/cli/cli_test.go`, and `.github/workflows/release.yml` via `runVersion(args []string, stdout, stderr io.Writer) int` and injectable `resolveVersionReleaseTagFunc` (defaulting to `deploy.ResolveReleaseTag` with a bounded `3s` timeout) so line 1 always prints `version.Version` and line 2 prints `version.FormatUpdateStatus(version.Version, tag)` when reachable, supporting `--no-update-check`, `GSD_NO_UPDATE_CHECK`, `--release-url <url>`, and `GSD_RELEASE_URL` (rejecting empty/duplicate/option-like `--release-url` with exit `2`), updating `.github/workflows/release.yml:39` to invoke `go run ./cmd/gsd version --no-update-check`, and setting `GSD_NO_UPDATE_CHECK=1` in `init()` inside `internal/cli/cli_test.go` with graceful non-failing line-1-only output when offline/unreachable. | `U2` (`236.002-T`) |
| `R-DAG-QUEUE-SKILL` | `826368E0` (`D2`) | Create first-class `/gsd-show-dag-queue` skill (`templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` + `.github/skills/gsd-show-dag-queue/SKILL.md`) and prompt shim (`templates/prompts/gsd-show-dag-queue.prompt.md.tmpl` + `.github/prompts/gsd-show-dag-queue.prompt.md`) implementing the eligible-only, DAG-tracked, capability-oriented pipeline readiness view, dependency/wave matrices, and narrative operator options. | `U3` (`236.003-T`), `U4` (`236.004-T`) |
| `R-DARK-MODE-SKILL` | `4CBA8629` (`D3`) | Create first-class `/gsd-dark-mode` skill (`templates/skills/gsd-dark-mode/SKILL.md.tmpl` + `.github/skills/gsd-dark-mode/SKILL.md`) and prompt shim (`templates/prompts/gsd-dark-mode.prompt.md.tmpl` + `.github/prompts/gsd-dark-mode.prompt.md`) codifying the `P-017` Stage & Ship dark-factory methodology, ordered sequences (`[215-S -> 218-S]`) and sets (`[215-S, 178-S, 125-S]`), mandatory pre-PR multi-persona + `rubber-duck` review, pre-authorized PR creation & merge approval, patient multi-round Copilot review polling, push-before-reply + `gh api graphql` `resolveReviewThread`, §1.6.1 `Copilot-Review-Body-Disposition: <review databaseId>` disposition markers, AFK autonomy, and `.backlogit/stash.jsonl` / `.gsd/config.yaml` (legacy `.autoharness/config.yaml`) carry-forward handling. | `U5` (`236.005-T`), `U6` (`236.006-T`) |
| `R-DRIFT-60FD0764` | `60FD0764` (`D4`) | Repair the Config Write-Back Variables table split at `.github/skills/install-harness/SKILL.md:513`, document `1.4.0` `chain`/`unavailable_*` in Step 3.4, replace stale `"all 14 remaining template skills"` with `"all remaining core template skills"`, register `gsd-show-dag-queue` and `gsd-dark-mode` in `install-harness/SKILL.md` (Primitive 4, Step 2.5, Step 2.7), fix `orchestrator.agent.md.tmpl` -> `_orchestrator.agent.md.tmpl` at `templates/agents/_orchestrator.agent.md.tmpl:116,589` (plus Trigger Phrases), and sync `.github/agents/_orchestrator.agent.md` frontmatter routes (`gemini-4-argon` / `google` / `high` / `long_context`), Step 1/Step 2 dogfood route examples, Model Routing prose, Trigger Phrases, `User-Facing Workflow Wrappers`, and provenance footer. | `U7` (`236.007-T`) |
| `R-MANIFEST-VERIFY` | `826368E0`, `4CBA8629`, `60FD0764` (`D5`) | Register `.github/skills/gsd-show-dag-queue/SKILL.md`, `.github/prompts/gsd-show-dag-queue.prompt.md`, `.github/skills/gsd-dark-mode/SKILL.md`, and `.github/prompts/gsd-dark-mode.prompt.md`, add `STATUS_ACTIVE: "active"` to `variables_used:`, and refresh the LF-normalized SHA-256 checksums of `.github/skills/install-harness/SKILL.md` and `.github/agents/_orchestrator.agent.md` in `.gsd/harness-manifest.yaml`, and update the skill/artifact count assertions in `internal/verifyworkspace/verify_test.go` (`len(rend): 89 -> 93`, `len(arts): 101 -> 105`, `len(names): 30 -> 32`, `len(all): 34 -> 36`) and `internal/verifyworkspace/skillrefs_test.go` (`len(names): 30 -> 32`). | `U8` (`236.008-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, has **zero inter-task file overlap** across `236.001-T`..`236.008-T` (19 distinct files total), obeys P-004 surface declarations (**`2` `harness-surface:harness-architect` tasks**: `236.001-T` and `236.002-T` covering every task that modifies production `.go` code; **`6` `harness-surface:none` tasks**: `236.003-T`..`236.008-T`, all of which are non-docs `harness-surface:none` tasks touching only templates, `.github/` mirrors, `.gsd/harness-manifest.yaml`, and `_test.go` files with zero production `.go` files), and fits well within the 2-hour rule (`size: S` across all `8` tasks `236.001-T`..`236.008-T`, `unsized: 0`, `histogram: {"S": 8}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`236.001-T`): Add `FormatUpdateStatus` Semver Release-Comparison Helper in `internal/version/`

* **Covers**: `R-VERSION-CMP` (`00EAD67D`, `D1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/version/version.go`
  - `internal/version/version_test.go`
* **Behavioral RED Helper Stub (`internal/version/version.go`) & RED Roster Test (`internal/version/version_test.go`)**:
  - In `internal/version/version.go`, export `FormatUpdateStatus(currentVer, latestTag string) string` stubbed in RED to return `""` so `TestFormatUpdateStatus` in `internal/version/version_test.go` fails on non-empty assertions.
  - In `internal/version/version_test.go`, add table-driven test `TestFormatUpdateStatus(t *testing.T)` (with marker `236.001-T:TestFormatUpdateStatus`) asserting:
    1. When `latestTag` is newer than `currentVer` (`currentVer = "1.6.0"`, `latestTag = "v1.7.0"`, `"V1.7.0"`, or `"1.6.1"`, or `currentVer = "1.6.0-rc.1"`, `latestTag = "v1.6.0"`), `FormatUpdateStatus` returns `"Update available: v1.7.0 (run 'gsd update' to upgrade)"` / `"Update available: v1.6.1 (run 'gsd update' to upgrade)"` / `"Update available: v1.6.0 (run 'gsd update' to upgrade)"`.
    2. When `latestTag` equals `currentVer` (`currentVer = "1.6.0"`, `latestTag = "v1.6.0"`, `"V1.6.0"`, or `"1.6.0"`) or is older than `currentVer` (`currentVer = "1.6.0"`, `latestTag = "v1.5.0"` or `"v1.6.0-rc.1"`), `FormatUpdateStatus` returns `"You are on the current stable version (v1.6.0)."`.
    3. When `currentVer` or `latestTag` is empty or not valid semver (`""`, `"invalid"`, `"v1.x"`), `FormatUpdateStatus` returns `""`.
  - In GREEN (`internal/version/version.go`):
    * Implement `FormatUpdateStatus(currentVer, latestTag string) string` by normalizing `cur := bundle.NormalizeSemver(currentVer)` and `lat := bundle.NormalizeSemver(latestTag)` **before** checking `!bundle.IsValidSemver(cur) || !bundle.IsValidSemver(lat)` (so uppercase `"V1.7.0"` is accepted), and comparing with `bundle.CompareSemver(lat, cur)` without modifying `internal/version/version_test.go`.
* **Acceptance Criteria**:
  1. `FormatUpdateStatus` normalizes with `bundle.NormalizeSemver` before `bundle.IsValidSemver`, accurately formats both the update-available and current-stable messages using `bundle.CompareSemver`, and returns `""` on invalid semver inputs.
  2. `go test -count=1 ./internal/version/...` passes with `0` failures.

### Unit 2 (`236.002-T`): Extend `gsd version` CLI with Second-Line Release Update Check, Flags/Env Guards, `release.yml` Pin & Graceful Offline Fallback

* **Covers**: `R-VERSION-CLI` (`00EAD67D`, `D1`)
* **Dependencies**: `236.001-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/cli/cli.go`
  - `internal/cli/cli_test.go`
  - `.github/workflows/release.yml`
* **Behavioral RED Helper Stub (`internal/cli/cli.go`) & RED Roster Test (`internal/cli/cli_test.go`)**:
  - In `internal/cli/cli.go`, add `const defaultVersionCheckTimeout = 3 * time.Second`, injectable package variable `var resolveVersionReleaseTagFunc = deploy.ResolveReleaseTag`, and stub `func runVersion(args []string, stdout, stderr io.Writer) int` (initially printing only `writeln(stdout, version.Version); return 0`), and wire `case "version": return runVersion(rest, stdout, stderr)`.
  - In `internal/cli/cli_test.go`, add a package `init()` (`func init() { _ = os.Setenv("GSD_NO_UPDATE_CHECK", "1") }`) so every baseline test in `package cli_test` (including `TestExistingCommandsUnchanged` in `op_test.go`, `TestCLIBasicCommands`, and `TestStatelessCLIOneAndDoneContract`) runs hermetically offline without modifying `op_test.go`, and add `TestVersionCommandUpdateCheck(t *testing.T)` (with marker `236.002-T:TestVersionCommandUpdateCheck`, calling `t.Setenv("GSD_NO_UPDATE_CHECK", "")` in subtests that exercise the check) asserting:
    1. When `resolveVersionReleaseTagFunc` (or an `httptest.NewServer` passed via `--release-url`) resolves a newer release tag (`v99.0.0`), `Run([]string{"version"}, &out, &errBuf)` exits `0`, prints `version.Version` on line 1, and prints `"Update available: v99.0.0 (run 'gsd update' to upgrade)"` on line 2.
    2. When `resolveVersionReleaseTagFunc` resolves the current version (`"v" + version.Version`) or an older version (`"v1.5.0"`), `Run([]string{"version"}, &out, &errBuf)` exits `0`, prints `version.Version` on line 1, and prints `"You are on the current stable version (v" + version.Version + ")."` on line 2.
    3. When `--no-update-check` is passed or `GSD_NO_UPDATE_CHECK` is set to `"1"` or `"true"`, `resolveVersionReleaseTagFunc` is not called, `Run` exits `0`, and stdout contains only line 1 (`version.Version`).
    4. When `resolveVersionReleaseTagFunc` returns an error (simulating offline/unreachable GitHub Releases), `Run([]string{"version"}, &out, &errBuf)` exits `0` with empty `stderr` and prints only line 1 (`version.Version`).
    5. When an unknown flag (e.g. `--bad-flag`), unexpected positional argument, empty `--release-url=`, duplicate `--release-url`, or option-like `--release-url` value (`--release-url --foo` or missing value) is passed, `Run` exits `2` with an error on `stderr`.
    6. `.github/workflows/release.yml` invokes `go run ./cmd/gsd version --no-update-check` in the `Validate tag matches internal/version/version.go` step so CI tag validation receives single-line output even when GitHub Releases is reachable.
  - In GREEN (`internal/cli/cli.go`, `.github/workflows/release.yml`):
    * Implement `runVersion(args []string, stdout, stderr io.Writer) int` and update `Usage` (`gsd version           Print the installed version and check for updates`) in `internal/cli/cli.go`, and update `.github/workflows/release.yml:39` to `project_version="$(go run ./cmd/gsd version --no-update-check)"`, without modifying `internal/cli/cli_test.go`.
* **Acceptance Criteria**:
  1. `gsd version` prints `version.Version` on line 1 and the release update status on line 2 when GitHub Releases is reachable, honors `--no-update-check` / `GSD_NO_UPDATE_CHECK` and `--release-url` / `GSD_RELEASE_URL` (rejecting empty, duplicate, or option-like `--release-url` values with exit `2`), exits `0` cleanly when offline, and `.github/workflows/release.yml:39` uses `--no-update-check`.
  2. `go test -count=1 ./internal/cli/...` passes with `0` failures and zero live outbound network requests.

### Unit 3 (`236.003-T`): Create First-Class `/gsd-show-dag-queue` Skill Template & Installed Mirror (`826368E0` Skill Pair)

* **Covers**: `R-DAG-QUEUE-SKILL` (`826368E0`, `D2`)
* **Dependencies**: `236.002-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl`
  - `.github/skills/gsd-show-dag-queue/SKILL.md`
* **Changes**:
  1. Author `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` and its byte-exact rendered mirror `.github/skills/gsd-show-dag-queue/SKILL.md` (with `037-DL` skill frontmatter `name: gsd-show-dag-queue`, `description`, `argument-hint: "[scope=all|stash|queue|track] [format=table|matrix|full]"`, zero model-routing/tier keys, single H1 `# GSD Show DAG Queue`, zero `{{#TOOL_SCOPE` markers, using only registered/derived manifest variables `{{BACKLOG_DIRECTORY}}`, `{{DOCS_DECISIONS}}`, `{{DOCS_PLANS}}`, `{{DOCS_CLOSURE}}`, `{{DOCS_COMPOUND}}`, `{{STATUS_QUEUED}}`, `{{STATUS_ACTIVE}}` — where `deriveTemplateVariables` supplies `STATUS_ACTIVE: "active"` from `.gsd/backlog-registry.yaml` and `U8` also adds `STATUS_ACTIVE: "active"` to `variables_used` in `.gsd/harness-manifest.yaml` — and provenance footer `Generated by gsd | Template: gsd-show-dag-queue/SKILL.md.tmpl`).
  2. Specify the 5-step workflow:
     - **Step 0 — Backlog Index Sync & Readiness Gates**: For `backlogit` workspaces, sync backlog index (`backlogit sync` / `backlogit_sync_index`), query active stash (`{{BACKLOG_DIRECTORY}}/stash.jsonl`) and queued/active shipments and backlog items (`{{BACKLOG_DIRECTORY}}/queue/`), invoke `gsd gate dag-readiness --json` and read-only `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json`, and scan `{{DOCS_CLOSURE}}/*.md` for open (`satisfied: false`) `READY_WITH_CONDITIONS` predecessor conditions. For stashless adapters (including `backlog-md`), state explicitly that no stash scan applies and scan all work items across the adapter's configured item sources (`{{BACKLOG_DIRECTORY}}/`) with the same DAG dependency and hold propagation (matching Orchestrator Step 0 `2a-hold`).
     - **Step 1 — Eligible-Only Filtering**: Exclude shipped/archived items, `HOLD` / operator-held items (`207-S` / `039-DL`), externally blocked items, and obsolete/superseded items; classify remaining items into **Immediate DAG Roots** vs. **Downstream Sequenced Units**.
     - **Step 2 — Capability-Oriented Feature/Outcome Table**: Group eligible items into cohesive capability tracks / feature sets that implement a useful operator outcome, mapping Shipments (`-S`), Deliberations (`-DL`), Features (`-F`), Tasks (`-T`), and Stash IDs with plain-language explanations.
     - **Step 3 — DAG Dependency & Wave Matrices**: Render the **Shipment & Stash DAG Dependency Matrix** (`blocks` edges, predecessor provenance, `pre_claim` eligibility verdict `ELIGIBLE` / `PENDING` / `EXTERNAL_BLOCKER`, and downstream unlocked units) and the **Capability Wave Matrix**.
     - **Step 4 — Executive Narrative & Recommended Operator Choices**: Present a narrative around the capability tracks and self-contained recommended target options (`Option 1`, `Option 2`, ...) conforming to the **Operator Choice Presentation Rule**.
* **Acceptance Criteria**:
  1. `.github/skills/gsd-show-dag-queue/SKILL.md` is the byte-exact render of `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` under `renderTemplate` using `deriveTemplateVariables` (and `.gsd/harness-manifest.yaml` `variables_used` once `STATUS_ACTIVE: "active"` is added in `U8`), with zero unresolved `{{...}}` placeholders and LF line endings.
  2. `go test -count=1 ./internal/verifyworkspace -run "TestAllTemplateFrontmatterConformity|TestToolScopeWholeCorpusParity"` and `.\.bin\gsd.exe gate line-endings --json` pass with `0` findings.

### Unit 4 (`236.004-T`): Create `/gsd-show-dag-queue` Prompt Shim Template & Installed Mirror (`826368E0` Prompt Pair)

* **Covers**: `R-DAG-QUEUE-SKILL` (`826368E0`, `D2`)
* **Dependencies**: `236.003-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl`
  - `.github/prompts/gsd-show-dag-queue.prompt.md`
* **Changes**:
  1. Author `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl` and its byte-exact rendered mirror `.github/prompts/gsd-show-dag-queue.prompt.md` with YAML frontmatter (`description`, `agent: Orchestrator`, `argument-hint: "[scope=all|stash|queue|track] [format=table|matrix|full]"`), single H1 `# GSD Show DAG Queue`, `## Intent`, `## Inputs`, and `## Requirements` routing through `.github/skills/gsd-show-dag-queue/SKILL.md` to render eligible-only stash and queue items in table and DAG matrix format oriented around cohesive features/capabilities with plain-language explanations and narrative operator choices, ending with `Generated by gsd | Template: gsd-show-dag-queue.prompt.md.tmpl`.
* **Acceptance Criteria**:
  1. `.github/prompts/gsd-show-dag-queue.prompt.md` is byte-identical to the rendered `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl` with LF line endings and zero unresolved `{{...}}` placeholders.
  2. `.\.bin\gsd.exe gate pre-review --base main --json` and `.\.bin\gsd.exe gate line-endings --json` pass with `0` findings.

### Unit 5 (`236.005-T`): Create First-Class `/gsd-dark-mode` Skill Template & Installed Mirror (`4CBA8629` Skill Pair)

* **Covers**: `R-DARK-MODE-SKILL` (`4CBA8629`, `D3`)
* **Dependencies**: `236.002-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl`
  - `.github/skills/gsd-dark-mode/SKILL.md`
* **Changes**:
  1. Author `templates/skills/gsd-dark-mode/SKILL.md.tmpl` and its byte-exact rendered mirror `.github/skills/gsd-dark-mode/SKILL.md` (with `037-DL` skill frontmatter `name: gsd-dark-mode`, `description`, `argument-hint: "[shipments=[215-S -> 218-S] | [215-S, 178-S, 125-S]] [carry_forward=paths]"`, zero model-routing/tier keys, single H1 `# GSD Dark Mode`, zero `{{#TOOL_SCOPE` markers, using only registered/derived manifest variables `{{BACKLOG_DIRECTORY}}`, `{{DOCS_PLANS}}`, `{{DOCS_DECISIONS}}`, `{{DOCS_CLOSURE}}`, `{{DOCS_MEMORY}}`, `{{STATUS_QUEUED}}`, `{{STATUS_ACTIVE}}` — where `deriveTemplateVariables` supplies `STATUS_ACTIVE: "active"` from `.gsd/backlog-registry.yaml` and `U8` also adds `STATUS_ACTIVE: "active"` to `variables_used` in `.gsd/harness-manifest.yaml` — and provenance footer `Generated by gsd | Template: gsd-dark-mode/SKILL.md.tmpl`).
  2. Codify the complete `P-017` Stage & Ship dark-factory methodology:
     - **Step 0 — `shipments` Argument Parsing, Sequence Ordering & Scope-Head Activation Preflight**: Support both ordered sequences (`[215-S -> 218-S]`, `215-S -> 178-S`, `215-S → 178-S`) and sets (`[215-S, 178-S, 125-S]`), honor the requested sequence order as the execution cursor while verifying DAG `blocks` edges, run the read-only `gsd gate pipeline-topology --mode agent --shipment {head_id} --phase pre_claim --json` activation preflight, and record `DARK_MODE_ACTIVE`, `DARK_MODE_START`, and `DARK_MODE_SCOPE`.
     - **Step 1 — AFK Operator Autonomy, Sound Engineering Judgment & Stop Conditions (`P-017`, `P-021`)**: Continue until all scoped work completes or an unsafe stop condition triggers `DARK_MODE_HALTED`; use sound, well-reasoned judgment while the operator is AFK; preserve `P-021` non-bypass (`DEFERRED SCOPE EXPANSION` capture without interrupting the run); and preserve the per-closure destructive `cascade-close` approval rule.
     - **Step 2 — Mandatory Pre-PR Multi-Persona Adversarial Review + `rubber-duck`**: Enforce multi-persona adversarial review **including `rubber-duck`** (`Correctness Reviewer`, `Security Reviewer`, `Concurrency Reviewer`, `Evidence Consistency Reviewer`, `Architecture Strategist`, `Maintainability Reviewer`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Template Integrity Reviewer`, and `rubber-duck`) on all plans/decisions and code before submitting a PR (`P0=0, P1=0`, `LOCAL_REVIEW_READY`, Pre-Readiness Documentation Consistency Audit, and full build/test/lint/gate pass).
     - **Step 3 — Carry-Forward Commit Handling (`P-011`)**: Codify carry-forward commit handling for `{{BACKLOG_DIRECTORY}}/stash.jsonl` (`.backlogit/stash.jsonl`), `.gsd/config.yaml` (and legacy `.autoharness/config.yaml` migration aliases), and operator-designated gitlinks/companion docs into the next feature branch via literal pathspecs (`git --literal-pathspecs add/commit`) without listing `.gsd/worktree-baseline.json` `ForeignPaths` in task `## File Budget` lists.
     - **Step 4 — Pre-Authorized PR Creation, Patient Multi-Round Copilot Review Polling, Push-Before-Reply & GraphQL Thread Resolution (`P-009`, `P-014`, `P-018`)**: Open PRs and approve merges under `merge_approval_pre_authorized: true`; wait patiently for Copilot reviews across multiple comment iterations (`gsd gate copilot-review <pr> --repo <owner/name> --json`); fix, commit, and **push** before replying (`addPullRequestReviewThreadReply`) and programmatically resolving each thread via `gh api graphql` (`resolveReviewThread`); post §1.6.1 `Copilot-Review-Body-Disposition: <review databaseId>` markers in top-level PR issue comments for threadless review-body findings; re-verify `gsd gate copilot-review` (`status: "PASS"`, `SATISFIED` / `NOT_APPLICABLE` per §1.9.4) and `headRefOid`; and merge via `--merge` (`P-009`).
* **Acceptance Criteria**:
  1. `.github/skills/gsd-dark-mode/SKILL.md` is the byte-exact render of `templates/skills/gsd-dark-mode/SKILL.md.tmpl` under `renderTemplate` using `deriveTemplateVariables` (and `.gsd/harness-manifest.yaml` `variables_used` once `STATUS_ACTIVE: "active"` is added in `U8`), with zero unresolved `{{...}}` placeholders and LF line endings.
  2. `go test -count=1 ./internal/verifyworkspace -run "TestAllTemplateFrontmatterConformity|TestToolScopeWholeCorpusParity"` and `.\.bin\gsd.exe gate line-endings --json` pass with `0` findings.

### Unit 6 (`236.006-T`): Create `/gsd-dark-mode` Prompt Shim Template & Installed Mirror (`4CBA8629` Prompt Pair)

* **Covers**: `R-DARK-MODE-SKILL` (`4CBA8629`, `D3`)
* **Dependencies**: `236.005-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/prompts/gsd-dark-mode.prompt.md.tmpl`
  - `.github/prompts/gsd-dark-mode.prompt.md`
* **Changes**:
  1. Author `templates/prompts/gsd-dark-mode.prompt.md.tmpl` and its byte-exact rendered mirror `.github/prompts/gsd-dark-mode.prompt.md` with YAML frontmatter (`description`, `agent: Orchestrator`, `argument-hint: "[shipments=[215-S -> 218-S] | [215-S, 178-S, 125-S]] [carry_forward=paths]"`), single H1 `# GSD Dark Mode`, `## Intent`, `## Inputs`, and `## Requirements` activating bounded `P-017` dark-factory execution through the Orchestrator and `.github/skills/gsd-dark-mode/SKILL.md`, honoring ordered sequences (`[215-S -> 218-S]`) and sets (`[215-S, 178-S, 125-S]`), mandatory pre-PR multi-persona + `rubber-duck` review, pre-authorized PR creation and merge approval, patient multi-round Copilot review polling, push-before-reply + `gh api graphql` `resolveReviewThread`, §1.6.1 `Copilot-Review-Body-Disposition: <review databaseId>` review-body disposition markers, AFK operator autonomy, and carry-forward commit handling for `.backlogit/stash.jsonl` and `.gsd/config.yaml` (legacy `.autoharness/config.yaml`), ending with `Generated by gsd | Template: gsd-dark-mode.prompt.md.tmpl`.
* **Acceptance Criteria**:
  1. `.github/prompts/gsd-dark-mode.prompt.md` is byte-identical to the rendered `templates/prompts/gsd-dark-mode.prompt.md.tmpl` with LF line endings and zero unresolved `{{...}}` placeholders.
  2. `.\.bin\gsd.exe gate pre-review --base main --json` and `.\.bin\gsd.exe gate line-endings --json` pass with `0` findings.

### Unit 7 (`236.007-T`): Repair `install-harness` Config Write-Back Table Split & Step 3.4 `1.4.0` Docs, Sync `_orchestrator.agent.md` Routes, and Fix `_orchestrator.agent.md.tmpl` Naming (`60FD0764`)

* **Covers**: `R-DRIFT-60FD0764` (`60FD0764`, `D4`)
* **Dependencies**: `236.004-T`, `236.006-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `.github/skills/install-harness/SKILL.md`
  - `templates/agents/_orchestrator.agent.md.tmpl`
  - `.github/agents/_orchestrator.agent.md`
* **Changes**:
  1. In `.github/skills/install-harness/SKILL.md`:
     - Repair the pre-existing Config Write-Back Variables table split around line 513 by moving the 5 orphaned table rows (`{{BROWSER_CLI}}`, `{{BROWSER_HEADLESS_FLAG}}`, `{{EXPERIMENT_BRANCH_PREFIX}}`, `{{EXPERIMENT_RESULTS_DIR}}`, `{{HARNESS_OVERRIDES_YAML}}`) directly into the **Config Write-Back Variables** table immediately after `| {{ANCHOR_REVIEW_REASONING_EFFORT}} | ... |`, before the three resolution prose paragraphs (`When config.model_routing.orchestrator is a plain string...`, `**Role-route tier fallback (P-013.5)**...`, `The anchor review route is always object-shaped...`).
     - In Step 1.3 (`.github/skills/install-harness/SKILL.md:577` pre-edit / `:622` post-edit after adding the new skill rows in `236.007-T`), replace the stale hardcoded phrase `"all 14 remaining template skills"` with `"all remaining core template skills"`.
     - In Step 3.4 (`Write Resolved Configuration`), explicitly name the `1.4.0` write-back template variables (`{{CONFIG_SCHEMA_VERSION}}`, `{{UNAVAILABLE_ROUTES_YAML}}`, `{{UNAVAILABLE_FAMILIES_YAML}}`, `{{STAGE_ESCALATION_CHAIN_YAML}}`, `{{STAGE_ESCALATION_DIRECT_PREFIX}}`, `{{SHIP_ESCALATION_CHAIN_YAML}}`, `{{SHIP_ESCALATION_DIRECT_PREFIX}}`) alongside the `stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, and `model_routing.unavailable_families` preservation rule.
     - Register `skills/gsd-show-dag-queue`, `skills/gsd-dark-mode`, `prompts/gsd-show-dag-queue`, and `prompts/gsd-dark-mode` in the Primitive 4 table, Step 2.5 (Skill Layer), and Step 2.7 (Prompt Layer).
  2. In `templates/agents/_orchestrator.agent.md.tmpl`:
     - Replace `orchestrator.agent.md.tmpl` with `_orchestrator.agent.md.tmpl` at line 116 (`(e.g., all touch _orchestrator.agent.md.tmpl)`) and line 589 (`Generated by gsd | Template: _orchestrator.agent.md.tmpl`).
     - Add `/gsd-dark-mode` and `/gsd-show-dag-queue` to the Trigger Phrases table and workflow alias note.
  3. In `.github/agents/_orchestrator.agent.md`:
     - Sync frontmatter lines 9–10 (`model_provider: "google"`, `model_family: "gemini-4-argon"`, preserving `reasoning_effort: "high"` and `context_tier: "long_context"`), Step 1 item 2 (line 254–255 -> `gemini-4-argon` / `google` / `high` / `long_context`), Step 2 item 3 (line 305–308 -> `gemini-4-hydrogen` / `google` / `high` / `long_context`), and the `## Model Routing` prose section (lines 352–354: `gemini-4-argon` / `google` / `high` / `long_context` for Orchestrator and Stage; `gemini-4-hydrogen` / `google` / `high` / `long_context` for Ship) to match `.gsd/config.yaml`.
     - Add `/gsd-dark-mode` and `/gsd-show-dag-queue` to the `## Trigger Phrases` table and `## User-Facing Workflow Wrappers` (lines 51–57), and append the canonical provenance footer `Generated by gsd | Template: _orchestrator.agent.md.tmpl`.
* **Acceptance Criteria**:
  1. The Config Write-Back Variables table in `.github/skills/install-harness/SKILL.md` is a single contiguous Markdown table with no orphaned rows after line 513, Step 1.3 uses `"all remaining core template skills"`, and Step 3.4 documents the `1.4.0` `chain`/`unavailable_*` write-back variables.
  2. `templates/agents/_orchestrator.agent.md.tmpl` uses `_orchestrator.agent.md.tmpl` at both line 116 and the footer, and `.github/agents/_orchestrator.agent.md` frontmatter, Step 1, Step 2, and `## Model Routing` prose match `.gsd/config.yaml` (`gemini-4-argon` / `google` / `high` / `long_context` for Orchestrator/Stage; `gemini-4-hydrogen` / `google` / `high` / `long_context` for Ship) with zero residual `claude-opus-5.5` references.
  3. `go test -count=1 ./internal/verifyworkspace -run "TestAllTemplateFrontmatterConformity|TestSkillRefsLiveWorkspaceHasNoDangling"` and `.\.bin\gsd.exe gate pre-review --base main --json` pass with `0` findings.

### Unit 8 (`236.008-T`): Register New Skills/Prompts & Refresh Checksums in `.gsd/harness-manifest.yaml` and Update `verifyworkspace` Skill/Artifact Count Tests

* **Covers**: `R-MANIFEST-VERIFY` (`826368E0`, `4CBA8629`, `60FD0764`, `D5`)
* **Dependencies**: `236.007-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `.gsd/harness-manifest.yaml`
  - `internal/verifyworkspace/verify_test.go`
  - `internal/verifyworkspace/skillrefs_test.go`
* **Changes**:
  1. In `.gsd/harness-manifest.yaml`:
     - Append 4 new artifact entries under `artifacts:`:
       * `.github/skills/gsd-show-dag-queue/SKILL.md` (`primitive: 4`, `template: "skills/gsd-show-dag-queue/SKILL.md.tmpl"`, LF-normalized SHA-256 `checksum`)
       * `.github/prompts/gsd-show-dag-queue.prompt.md` (`primitive: 6`, `template: "prompts/gsd-show-dag-queue.prompt.md.tmpl"`, LF-normalized SHA-256 `checksum`)
       * `.github/skills/gsd-dark-mode/SKILL.md` (`primitive: 4`, `template: "skills/gsd-dark-mode/SKILL.md.tmpl"`, LF-normalized SHA-256 `checksum`)
       * `.github/prompts/gsd-dark-mode.prompt.md` (`primitive: 6`, `template: "prompts/gsd-dark-mode.prompt.md.tmpl"`, LF-normalized SHA-256 `checksum`)
     - Add `STATUS_ACTIVE: "active"` under `variables_used:` alongside `STATUS_QUEUED: "queued"`.
     - Refresh the LF-normalized SHA-256 `checksum` and `note` for `.github/skills/install-harness/SKILL.md` and `.github/agents/_orchestrator.agent.md`.
  2. In `internal/verifyworkspace/verify_test.go`:
     - In `TestVerifyWorkspaceOnRepository`: update expected `len(rend)` from `89` to `93`, `len(rend)+len(skip)` from `101` to `105`, `len(arts)` from `101` to `105`, and `len(names)` (`CoreTemplateSkillNames`) from `30` to `32`.
     - In `TestAgentSkillReferencesDogfoodWorkspace`: update expected `len(names)` from `30` to `32` and `len(all)` from `34` to `36`.
  3. In `internal/verifyworkspace/skillrefs_test.go`:
     - In `TestSkillRefsAllCoreTemplateSkillsResolveInstalled`: update expected `len(names)` from `30` to `32`.
* **Acceptance Criteria**:
  1. `.\.bin\gsd.exe verify-workspace --workspace . --json` exits `0` with `status: "PASS"`, `blockers: []`, `strict_schema_blockers: []`, `unresolved: []`, `rendered: 93`, `skipped: 12`, and `unchanged` checksums for all 6 added/updated artifacts.
  2. `go test -count=1 ./...`, `.\.bin\gsd.exe gate pre-review --base main --json`, and `.\.bin\gsd.exe gate line-endings --json` pass with `0` findings (including `TestDOC01ZeroFindingsOnCurrentRepository` and `DOC-01` after `Ship` replaces `` `O_CREATE|O_EXCL` `` with `` `O_CREATE` / `O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` during `243-S` CI remediation `fix-ci`, per `8B30C0D7`).

---

## 3. P-006 Plan Hardening & Carry-Forward Execution Contract

Because this plan adds 2 core template skills, 2 prompt shims, modifies `gsd version` CLI behavior (`internal/cli/cli.go`, `internal/version/version.go`), and updates `.gsd/harness-manifest.yaml` and `internal/verifyworkspace/` count invariants, `requires_plan_hardening: "yes"` applies under P-006.

### 3.1 Edge-Case & Failure-Mode Hardening Matrix

| Risk / Failure Mode | Affected Units | Hardening Mitigation Built Into Plan |
|---|---|---|
| **H1 — `gsd version` network latency or offline failure breaking `release.yml`, scripts, or unit tests** | `U1` (`236.001-T`), `U2` (`236.002-T`) | Line 1 always prints `version.Version` (`1.6.0`) first; the update check uses a bounded `3s` context timeout, honors `--no-update-check` / `GSD_NO_UPDATE_CHECK`, and fails open (omitting line 2 and returning exit `0` with empty `stderr`) whenever offline or unreachable. `.github/workflows/release.yml:39` is updated in `U2` to `go run ./cmd/gsd version --no-update-check`, and `func init() { _ = os.Setenv("GSD_NO_UPDATE_CHECK", "1") }` in `internal/cli/cli_test.go` keeps all baseline tests in `package cli_test` (`cli_test.go` and `op_test.go`) hermetic. |
| **H2 — Inter-task file overlap on `.gsd/harness-manifest.yaml` and `verifyworkspace` count tests** | `U1`..`U8` (`236.001-T`..`236.008-T`) | `U1` and `U2` (`harness-surface:harness-architect`) run first before any new `templates/skills/` directory exists so `build-feature`'s full `go test ./...` sees `30` skills and `101` manifest artifacts; per `_ship.agent.md` Step 2 item 4 (`for a non-docs harness-surface:none task ... do not delegate to build-feature: make the requested change first, then run the task's recorded verification commands exactly as recorded`), `U3`..`U7` run their recorded targeted verification commands (`TestAllTemplateFrontmatterConformity|TestToolScopeWholeCorpusParity`, `gsd gate pre-review`, `gsd gate line-endings`) without triggering `TestVerifyWorkspaceOnRepository` mid-sequence; and `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go`, and `internal/verifyworkspace/skillrefs_test.go` are updated atomically in final task `U8` (`236.008-T`), which runs full `go test -count=1 ./...` and `gsd verify-workspace`. |
| **H3 — `ART-01` HTML comment section-marker false positives & §1.6.1 disposition marker accuracy** | `U3`..`U7` (`236.003-T`..`236.007-T`) | `U5` and `U6` use the exact plain-text §1.6.1 review-body disposition marker `Copilot-Review-Body-Disposition: <review databaseId>` and gate verdict `status: "PASS"` (`SATISFIED` / `NOT_APPLICABLE`), and introduce no raw `BEGIN:` / `END:` HTML comment markers outside code fences. |
| **H4 — `FOREIGN_FILE_OVERLAP` at `pre_claim` on pre-existing dirty `references/*` submodule gitlinks & `8B30C0D7` CI remediation on `docs/closure/242-S-235-F-post-merge-closure.md:244`** | Shipment `243-S` (`Ship` handoff & `fix-ci`) | None of `references/awesome-agent-skills`, `references/awesome-copilot`, `references/hve-core`, or `references/tokenmasterx` is listed in any task's `## File Budget`. During Ship Step 1d's automatic pre-claim carry-forward commit (`chore(backlog): carry forward pre-claim backlog state`), Ship stages ONLY `details.carry_forward_paths` and never stages `details.foreign_excluded_paths` (`_ship.agent.md` line 251). After leaf task execution (`236.001-T`..`236.008-T`) and all per-task `leaf-diff` checks complete (and before Step 3 pre-PR review / PR creation), the operator's explicit activation-prompt directive authorizes a standalone post-task gitlink update commit on the `243-S` feature branch for `references/{awesome-agent-skills,awesome-copilot,hve-core,tokenmasterx}` (matching the `238-S` `f4a7f3ff6392c8d4111266d7f78abe977fa197e0` precedent). In addition, per Stage-handback remediation of `8B30C0D7`, `Ship` is authorized during `243-S` CI remediation (`fix-ci` on PR #104) to replace `` `O_CREATE|O_EXCL` `` with `` `O_CREATE` / `O_EXCL` `` at `docs/closure/242-S-235-F-post-merge-closure.md:244` (the Follow-ups table row for `F6580E6A`, triaged and reconciled in Deliberation §3.1/§3.2) so `go test -count=1 ./...` (`TestDOC01ZeroFindingsOnCurrentRepository`) and `gsd gate pre-review --base main --json` (`DOC-01`) pass with `0` findings. |

---

## 4. End-to-End Verification Matrix

| Gate ID | Command | Pass Criterion |
|---|---|---|
| `V1` | `go build -o .\.bin\gsd.exe ./cmd/gsd && go test -count=1 ./...` | Exit `0`; all packages pass including `internal/version`, `internal/cli`, and `internal/verifyworkspace`. |
| `V2` | `.\.bin\gsd.exe verify-workspace --workspace . --json` | Exit `0`; `status: "PASS"`, `blockers: []`, `strict_schema_blockers: []`, `unresolved: []`, `rendered: 93`, `skipped: 12`. |
| `V3` | `.\.bin\gsd.exe gate pre-review --base main --json` | Exit `0`; `ART-01`, `ART-02`, `PAR-01`, and `DOC-01` all report `0` findings. |
| `V4` | `.\.bin\gsd.exe gate line-endings --json` | Exit `0`; `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `missing_eof_newline_count: 0`. |
| `V5` | `npx --yes markdownlint-cli2 "docs/decisions/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-deliberation.md" "docs/plans/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan.md" ".github/skills/gsd-show-dag-queue/SKILL.md" ".github/skills/gsd-dark-mode/SKILL.md" ".github/prompts/gsd-show-dag-queue.prompt.md" ".github/prompts/gsd-dark-mode.prompt.md" ".github/skills/install-harness/SKILL.md" ".github/agents/_orchestrator.agent.md"` | Exit `0` with `0` markdownlint violations (`MD001`, `MD025`, `MD041` clean). |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md`.
