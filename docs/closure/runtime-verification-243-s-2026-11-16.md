# Runtime Verification and Documentation Consistency Audit Evidence — 243-S (236-F)

This record is the shipment evidence record for the Pre-Readiness Documentation
Consistency Audit and the runtime-verification validator evidence of shipment
`243-S` (feature `236-F`, `Wave 1 (Option 1): Operator Pipeline Skills
(/gsd-show-dag-queue, /gsd-dark-mode), gsd version Release Update Check, and
Install/Orchestrator Drift Remediation`). It is not the post-merge closure
artifact.

## Revisions

* `last_code_affecting_head`: `86325983b33cc7f7f788da32a14bb67098c928`
* Observed revision for the pre-readiness documentation consistency audit and
  persona review: `86325983b33cc7f7f788da32a14bb67098c928` (initial
  multi-persona + `rubber-duck` + `Evidence Consistency Reviewer` audit at
  `72d93dc31891ad9a40c26905d549fdad72d6da89`, pre-PR review fixes in
  `9e761bfd0dc05d57db9f8f9fe7608be10ac8809e`, P-021 C2 stash intake in
  `84afde3fba5490105c2fb243a192495a74d542f1`, PR #104 round-1 Copilot review
  fixes in `e219133f2aed39792e3028f47b33271090e33db2`, PR #104 round-2 Copilot
  review fixes in `3522f929de021a10cf1139a9a48fbde0020caf64`, PR #104 round-3
  Copilot review fixes in `0fcbcba56d3a09ad14492489454c872568d80d28`,
  Stage-handback remediation (`50212CA6` & `8B30C0D7`) in
  `2e2f11c98e2480c32594d5746a3298ee7bb5777f`, PR #104 round-4 Copilot review
  fixes in `86325983b33cc7f7f788da32a14bb67098c928`, and bounded delta re-audit
  run against the candidate tree updating this evidence record and the Ship
  memory record)
* Branch: `feat/wave-1-option-1-operator-pipeline-skills-gsd-sho`

The commit that adds this file is never named inside this file; the PR body
`## Local Review Readiness` block carries the current reviewed HEAD.

## Pre-Readiness Documentation Consistency Audit

* Verdict: `AUDIT_FOLLOWUPS`
* Applied per `.github/instructions/shipment-documentation-audit.instructions.md`
  by the `Evidence Consistency Reviewer` against the committed branch tree at
  `72d93dc31891ad9a40c26905d549fdad72d6da89`, remediated in
  `9e761bfd0dc05d57db9f8f9fe7608be10ac8809e` and
  `84afde3fba5490105c2fb243a192495a74d542f1`, and delta re-audited against the
  candidate tree adding this record and
  `docs/memory/2026-11-16/ship-243-s-option1-operator-pipeline-skills-and-cli-ergonomics.md`,
  followed by Stage-handback remediation of `50212CA6` and `8B30C0D7`.
* In-scope finding resolved in `9e761bfd0dc05d57db9f8f9fe7608be10ac8809e`:
  - `templates/agents/_orchestrator.agent.md.tmpl`: updated the dogfood
    example in `## Model Routing` to reflect `.gsd/config.yaml`
    (`gemini-4-argon`/`google` for `stage` and `gemini-4-hydrogen`/`google`
    for `ship`) rather than retired `claude-opus-5`/`claude-sonnet-5` values.
* Out-of-scope pre-existing items captured as P-021 C2 `DEFERRED SCOPE EXPANSION`
  stash entries in `.backlogit/stash.jsonl` (`84afde3fba5490105c2fb243a192495a74d542f1`):
  - **Consumed & archived in `243-S` Stage-handback remediation** (moved to
    `.backlogit/archive/stash.jsonl`):
    - `8B30C0D7` (`bug`, `high`): `docs/closure/242-S-235-F-post-merge-closure.md:244`
      unescaped pipe inside `` `O_CREATE|O_EXCL` `` breaking the 3-column
      Follow-ups table (`DOC-01` / `TestDOC01ZeroFindingsOnCurrentRepository`
      finding on `main`); resolved via Stage-authorized `fix-ci` replacement to
      `` `O_CREATE` / `O_EXCL` ``.
    - `50212CA6` (`task`, `low`, Stage-owned data-currency gap routed to Stage
      per the Stage-Handback Rule): `plan_review_cycles: 1` vs `2` and
      `install-harness/SKILL.md:577` vs `:622` line citations in
      `docs/plans/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan.md`
      and `docs/reviews/2026-11-16-option1-operator-pipeline-skills-and-cli-ergonomics-plan-review.md`;
      resolved in place by Stage.
  - **Retained active in `.backlogit/stash.jsonl`** (`3` remaining `243-S`
    deferred entries):
    - `0A2BA2DE` (`bug`, `medium`): `internal/deploy/deploy.go` URL validation,
      uppercase-`V` normalization order in `ResolveReleaseTag`, and `downloadFile`
      redirect/size bounds.
    - `6E3E768E` (`task`, `low`): `.github/skills/install-harness/SKILL.md`
      pre-existing `Status Variables` table split (`lines 242-299`) and Step 4.4
      item 8 dark-factory verification expansion.
    - `50F5C620` (`task`, `low`): `.github/prompts/install-harness.prompt.md:16`
      stale `"all 14 remaining template skills"` phrasing.

## Local Review

* Mode: `report-only`; outcome `READY_WITH_FOLLOWUPS`; blocking findings
  `P0=0, P1=0`.
* Pattern retrieval: `PATTERN_RETRIEVAL_OK 12 classes`
  (`docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md`).
* Personas run: `Correctness Reviewer`, `Security Reviewer`,
  `Maintainability Reviewer`, `Template Integrity Reviewer`,
  `Evidence Consistency Reviewer`, and `rubber-duck` adversarial reviewer.
* In-scope findings fixed in `9e761bfd0dc05d57db9f8f9fe7608be10ac8809e`:
  - `cmd/gsd/main_test.go`: set `GSD_NO_UPDATE_CHECK=1` and cleared
    `GSD_RELEASE_URL` in `TestRunEntrypoint` so `go test ./cmd/gsd` remains
    hermetic even once GitHub Releases exist.
  - `internal/cli/cli.go` & `internal/cli/cli_test.go`: added
    `validateVersionReleaseURL` (requiring `https`, or `http` on loopback hosts
    only, with no userinfo, query, or fragment; returning exit `2` on invalid
    `--release-url` and failing open on invalid `GSD_RELEASE_URL`), deduplicated
    flag parsing in `runVersion`, documented `--no-update-check` and
    `--release-url <url>` in `Usage` / `VersionUsage`, and reset `called` per
    subcase in `TestVersionCommandUpdateCheck`.
  - `.github/workflows/release.yml`: appended `--no-update-check` to line 80
    (`./dist/gsd-linux-amd64 version --no-update-check`).
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl` &
    `.github/skills/gsd-dark-mode/SKILL.md`: aligned Step 0 active-head resume
    handling (`head: active (resume)` without probing `--phase pre_claim`),
    replaced hardcoded Go toolchain commands and `main` branch literals with
    manifest template variables (`{{BUILD_CHECK_COMMAND}}`,
    `{{LINT_COMMAND}}`, `{{TEST_COMMAND}}`, `{{DEFAULT_BRANCH}}`,
    `{{DOCS_ROOT}}`, `{{REPO_OWNER}}`, `{{REPO_NAME}}`, `{{MAX_WAIT}}`),
    qualified `.github/instructions/github-pr-automation.instructions.md`
    §1.6.1 and §1.9.4 references, clarified `rubber-duck` fallback, and
    referenced authorized `admin_fallback_pre_authorized` handling per
    `.github/agents/_ship.agent.md`.
  - `templates/prompts/gsd-dark-mode.prompt.md.tmpl` &
    `.github/prompts/gsd-dark-mode.prompt.md`: replaced hardcoded
    `.backlogit/stash.jsonl` in the template with
    `{{BACKLOG_DIRECTORY}}/stash.jsonl` and qualified
    `.github/instructions/github-pr-automation.instructions.md` §1.6.1.
  - `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` &
    `.github/skills/gsd-show-dag-queue/SKILL.md`: gated shipment `pre_claim`
    probes on `features.shipments: {{FEATURE_SHIPMENTS}}` and `{{STATUS_QUEUED}}`
    candidates (reporting `{{STATUS_ACTIVE}}` shipments as in-flight), and
    replaced repo-internal IDs with generic placeholders.
  - `.github/skills/install-harness/SKILL.md`: aligned Step 2.5
    `gsd-dark-mode/SKILL.md` gating with `Primitive 4 and P-017`.
  - `templates/agents/_orchestrator.agent.md.tmpl`: updated stale dogfood
    route example to `gemini-4-argon`/`google` and `gemini-4-hydrogen`/`google`.
  - `.gsd/harness-manifest.yaml`: refreshed LF-normalized SHA-256 checksums for
    the four updated manifest-tracked artifacts.
* Out-of-scope follow-ups remaining active in `.backlogit/stash.jsonl`:
  `0A2BA2DE`, `6E3E768E`, `50F5C620` (`8B30C0D7` and `50212CA6` were consumed
  and archived into `.backlogit/archive/stash.jsonl` during `243-S`
  Stage-handback remediation).
* PR #104 Copilot round-1 in-scope findings (`PRRT_kwDOVWDC_s63zV5Y`,
  `PRRT_kwDOVWDC_s63zV5l`, `PRRT_kwDOVWDC_s63zV5y`, `PRRT_kwDOVWDC_s63zV59` on
  review `5915752406`) fixed in `e219133f2aed39792e3028f47b33271090e33db2`:
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl` &
    `.github/skills/gsd-dark-mode/SKILL.md`: resolved `copilot_review.enforcement`
    and `copilot_review.max_wait_seconds` from `.gsd/workspace-profile.yaml`
    rather than hardcoding `--enforcement auto`, required a scope-matching
    `DARK_MODE_ACTIVE` activation record with `merge_approval_pre_authorized: true`
    (or explicit operator approval) before emitting `DARK_MODE_MERGE_AUTHORIZED`,
    and passed `--mode agent --shipment {shipment_id}` explicitly to the
    `lifecycle --capture-baseline` command.
  - `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl` &
    `.github/prompts/gsd-show-dag-queue.prompt.md`: aligned `pre_claim` gating
    with the skill (`queued` candidates only when `features.shipments` is
    enabled, reporting `active` shipments as in-flight, and evaluating task
    dependencies directly otherwise).
  - `.gsd/harness-manifest.yaml`: refreshed LF-normalized SHA-256 checksums for
    `.github/skills/gsd-dark-mode/SKILL.md` and
    `.github/prompts/gsd-show-dag-queue.prompt.md`.
* PR #104 Copilot round-2 in-scope findings (`PRRT_kwDOVWDC_s63zg6V`,
  `PRRT_kwDOVWDC_s63zg6r`, plus review-body findings
  `PRR_kwDOVWDC_s8AAAABYJya0w:body:1` and `PRR_kwDOVWDC_s8AAAABYJya0w:body:2` on
  review `5915843283`) fixed in `3522f929de021a10cf1139a9a48fbde0020caf64`:
  - `internal/cli/cli.go` & `internal/cli/cli_test.go`: rejected empty `?` and
    `#` query/fragment delimiters in `validateVersionReleaseURL` (`u.ForceQuery`
    and `strings.ContainsAny(val, "?#")`) with regression tests.
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl`,
    `.github/skills/gsd-dark-mode/SKILL.md`,
    `templates/prompts/gsd-dark-mode.prompt.md.tmpl`, &
    `.github/prompts/gsd-dark-mode.prompt.md`: required `--operator-reason`
    when `copilot_review.enforcement` is `disabled` and accepted audited
    `DISABLED` without claiming review completion; required paginating **all**
    Copilot `reviews` and `reviewThreads` (preserving prior-push body
    dispositions while applying `HEAD` freshness only to completion); required
    re-running local review and gates whenever `HEAD` advances before updating
    PR body `Reviewed HEAD`; and refreshed manifest checksums in
    `.gsd/harness-manifest.yaml`.
* PR #104 Copilot round-3 in-scope review-body findings
  (`PRR_kwDOVWDC_s8AAAABYJ-ayg:body:1` and `PRR_kwDOVWDC_s8AAAABYJ-ayg:body:2` on
  review `5916039882`) fixed in `0fcbcba56d3a09ad14492489454c872568d80d28`:
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl`,
    `.github/skills/gsd-dark-mode/SKILL.md`,
    `templates/prompts/gsd-dark-mode.prompt.md.tmpl`, &
    `.github/prompts/gsd-dark-mode.prompt.md`: made Copilot polling, GraphQL
    thread resolution, §1.6.1 disposition markers, and `gh pr merge` conditional
    on GitHub hosting while routing non-GitHub hosts through `pr-lifecycle`
    with local readiness (`P-014`), explicit/pre-authorized approval, and
    two-parent merge commits (`P-009`).
  - `templates/skills/gsd-show-dag-queue/SKILL.md.tmpl` &
    `.github/skills/gsd-show-dag-queue/SKILL.md`: resolved the effective
    backlog root (honoring `BACKLOGIT_WORKSPACE_DIR` override before falling
    back to `{{BACKLOG_DIRECTORY}}` / `.backlogit`) prior to scanning
    `<effective_backlog_root>/stash.jsonl` and `queue/*.md`.
  - `.gsd/harness-manifest.yaml`: refreshed LF-normalized SHA-256 checksums for
    `.github/skills/gsd-show-dag-queue/SKILL.md`,
    `.github/skills/gsd-dark-mode/SKILL.md`, and
    `.github/prompts/gsd-dark-mode.prompt.md`.
* PR #104 Copilot round-4 in-scope findings (`PRRT_kwDOVWDC_s630z2A`,
  `PRRT_kwDOVWDC_s630z2O`) fixed in `86325983b33cc7f7f788da32a14bb67098c928`:
  - `templates/skills/gsd-dark-mode/SKILL.md.tmpl`,
    `.github/skills/gsd-dark-mode/SKILL.md`,
    `templates/prompts/gsd-dark-mode.prompt.md.tmpl`, &
    `.github/prompts/gsd-dark-mode.prompt.md`: checked originating author
    before resolving and restricted `resolveReviewThread` auto-resolution to
    addressed bot-authored threads (never auto-resolving human-authored
    threads per `.github/instructions/github-pr-automation.instructions.md`).
  - `internal/version/version.go` & `internal/version/version_test.go`:
    distinguished prerelease builds (`No newer release available (running
    prerelease v%s; latest release v%s).`) from stable releases in
    `FormatUpdateStatus` (stripping `+build` metadata before testing for `-`),
    with unit tests for prerelease-newer, prerelease-equal, and build-metadata
    cases.
  - `.gsd/harness-manifest.yaml`: refreshed LF-normalized SHA-256 checksums for
    `.github/skills/gsd-dark-mode/SKILL.md` and
    `.github/prompts/gsd-dark-mode.prompt.md`.

## Task Commits (`236.001-T`..`236.008-T`) & Post-Task Commits

| Unit / Step | Commit | Summary |
|---|---|---|
| `236.001-T` (`U1`) | `93e11a3beae5c9249bba5af5c0e1ff367335ac23` | `FormatUpdateStatus` semver release comparison in `internal/version/` |
| `236.002-T` (`U2`) | `77bbab3076912adb16e309ef291db94cd46b66fb` | `runVersion` second-line update check, flags/env guards, and `release.yml` flag |
| `236.003-T` (`U3`) | `32edde0e6d12cb1869c6286e14c1644b577d1b03` | `/gsd-show-dag-queue` skill template and installed mirror |
| `236.004-T` (`U4`) | `080a143e3ed70264ab24dfa903e42f8d56914343` | `/gsd-show-dag-queue` prompt shim template and installed mirror |
| `236.005-T` (`U5`) | `42a02651d75a2172f00ef9f87e468caebf3d0d7e` | `/gsd-dark-mode` skill template and installed mirror |
| `236.006-T` (`U6`) | `2f35a8cd373f273c00ea5e9fa645a209382e6b87` | `/gsd-dark-mode` prompt shim template and installed mirror |
| `236.007-T` (`U7`) | `b4038fabb650cfe10b54e1e40194d8fac6d153a4` | `install-harness` table/docs fixes, `_orchestrator.agent.md` sync, and `_orchestrator.agent.md.tmpl` naming |
| `236.008-T` (`U8`) | `6fcee304f4c4be185bfef3cbb287c2a1e3cad06e` | Register 4 new skills/prompts, add `STATUS_ACTIVE`, refresh checksums, update `verifyworkspace` counts |
| Post-task `references/*` | `72d93dc31891ad9a40c26905d549fdad72d6da89` | Commit 4 `references/*` submodule gitlinks per operator directive |
| Pre-PR review fixes | `9e761bfd0dc05d57db9f8f9fe7608be10ac8809e` | Address multi-persona and `rubber-duck` review findings |
| P-021 C2 stash intake | `84afde3fba5490105c2fb243a192495a74d542f1` | Commit captured deferred entries `8B30C0D7`, `0A2BA2DE`, `6E3E768E`, `50F5C620`, `50212CA6` |
| PR #104 Copilot R1 fixes | `e219133f2aed39792e3028f47b33271090e33db2` | Resolve all 4 PR #104 Copilot round-1 threads (`enforcement`, `merge_approval_pre_authorized`, `pre_claim` queued-only, `--shipment` flag) |
| PR #104 Copilot R2 fixes | `3522f929de021a10cf1139a9a48fbde0020caf64` | Resolve PR #104 Copilot round-2 threads and body findings (`disabled` `--operator-reason`, full review pagination, `HEAD`-change re-review, empty `?`/`#` URL delimiter rejection) |
| PR #104 Copilot R3 fixes | `0fcbcba56d3a09ad14492489454c872568d80d28` | Resolve PR #104 Copilot round-3 review-body findings (GitHub-conditional Step 4 lifecycle and `BACKLOGIT_WORKSPACE_DIR` effective backlog root) |
| Stage-handback remediation (`50212CA6` + `8B30C0D7`) | `2e2f11c98e2480c32594d5746a3298ee7bb5777f` | Apply Stage-handback remediation (`50212CA6` plan/review metadata currency, `8B30C0D7` `docs/closure/242-S-235-F-post-merge-closure.md:244` table-pipe fix), archive both stash entries, and resolve `checkpoint-20261116-070200.json` |
| PR #104 Copilot R4 fixes | `86325983b33cc7f7f788da32a14bb67098c928` | Resolve PR #104 Copilot round-4 threads (`PRRT_kwDOVWDC_s630z2A` bot-only thread resolution, `PRRT_kwDOVWDC_s630z2O` prerelease status in `FormatUpdateStatus`) and refresh manifest checksums |

## Runtime Verification (validator evidence)

* Verdict: `PASS` (`surface: cli`, `adapter: command`).
* Observed at `last_code_affecting_head`: `86325983b33cc7f7f788da32a14bb67098c928`.

| Probe | Result |
|---|---|
| `go build -o .\.bin\gsd.exe ./cmd/gsd` | exit `0`; `.\.bin\gsd.exe version --no-update-check` prints `1.6.0` |
| `go vet ./...` and `GOOS=linux go vet ./...` | exit `0`, `0` issues on Windows and Linux |
| `GOTOOLCHAIN=go1.27.0 golangci-lint run` | exit `0`, `0 issues.` |
| `go test -count=1 ./internal/detectors/doc/...` and full `go test -count=1 ./...` | PASS (`0` failures across the entire repository, including `TestDOC01ZeroFindingsOnCurrentRepository`; `go test -p 4 -count=1 ./...` passed 27/28 packages and `go test -count=1 ./internal/ops/...` passed standalone in `47.321s` without Windows NTFS lock contention) |
| `.\.bin\gsd.exe verify-workspace --workspace . --json` | exit `0`; `blockers: []`, `strict_schema_blockers: []`, `unresolved: []`, `rendered: 93`, `skipped: 12`, `0` checksum mismatches |
| `.\.bin\gsd.exe gate pre-review --base main --json` | exit `0`; `ART-01: 0`, `ART-02: 0`, `DOC-01: 0`, `PAR-01: 0` (`total_findings: 0`) |
| `.\.bin\gsd.exe gate line-endings --json` | `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, and `0` missing-EOF-newline hits across all `243-S` modified/added files (on the committed branch tree `.backlogit/queue/243-S.md`, `.backlogit/queue/236-F.md`, and `.backlogit/queue/236.001-T.md`..`236.008-T.md` remain at `status: queued` while local `backlogit` move-to-done copies are uncommitted working-tree state deferred to Step 5 post-merge closure) |
| `npx --yes markdownlint-cli2` over all touched `.md` files | exit `0`; `0 issues in 0 files` |

Manual checkpoints: none required. Blocked prerequisites: none. No unsupported
automation was simulated.
