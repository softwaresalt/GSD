---
title: "Deliberation: Copilot-Review Gate Hardening, Effective-Permission Marker Verification, CI Enforcement, and Review-Recorder Input Containment"
description: "Stage deliberation (P-021 C5/C6) for stash entries 3FC709F9, F373C349, 5383C4C3, F15933A0, ED0AE060, 9C89DF42, C1177E75, 2E6761C1, F5E3A976, 1AD61D32, and BE43E5F1 into Feature 224-F / Shipment 231-S"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "3FC709F9"
  - "F373C349"
  - "5383C4C3"
  - "F15933A0"
  - "ED0AE060"
  - "9C89DF42"
  - "C1177E75"
  - "2E6761C1"
  - "F5E3A976"
  - "1AD61D32"
  - "BE43E5F1"
requires_plan_hardening: "yes"
---

# Deliberation: Copilot-Review Gate Hardening, Effective-Permission Marker Verification, CI Enforcement, and Review-Recorder Input Containment (`231-S` / `224-F`)

## 1. Problem Frame

During the staging, execution, and review of shipments `208-S` (`201-F`, PR #509 and PR #511), `209-S` (`202-F`, PR #514 and PR #515), and `225-S` (`218-F`, PR #55), ten deferred scope expansions (`P-021 C2`) and one Ship closure follow-up (`1AD61D32`) were captured across `internal/gates/`, `internal/cli/`, `internal/ops/`, `templates/instructions/github-pr-automation.instructions.md.tmpl`, `templates/policies/workflow-policies.md.tmpl`, and `.github/workflows/ci.yml`:

1. **`3FC709F9` (`high` / `bug`, P-021 C2 from `208-S` / `201-F`) & `F373C349` (`medium` / `task`, overlapping P-021 C2 from `208-S` / `201-F`)**:
   * In `internal/gates/copilot_review.go` (`trustedDispositions`), a `Copilot-Review-Body-Disposition: <review_id>` marker comment clears the fail-closed P-018 `UNDISPOSITIONED_BODY_FINDINGS` verdict whenever its `authorAssociation` is in `OWNER`, `MEMBER`, or `COLLABORATOR`. Those values describe affiliation rather than effective repository permission: a repository `MEMBER` or outside `COLLABORATOR` may hold only `read` or `triage` permission, allowing a user without `write` access to clear blocking review-body findings.
   * Furthermore, `trustedDispositions` does not verify that the comment author is a `User` (`__typename == "User"`) rather than a `Bot` or non-user principal (`F373C349`), and `ParseStructuredBodyFindings` does not count anchored finding items in the `N open findings` span (or distinguishes anchored items vs raw `#discussion_r` substring occurrences) (`F373C349`).
2. **`5383C4C3` (`medium` / `task`, P-021 C2 from `208-S` / `201-F`)**:
   * In the open-findings span of a Copilot review body, counting a `#discussion_r<id>` anchor on a finding item without verifying that `<id>` matches the `databaseId` (or REST `id`) of a real Copilot-authored inline review thread comment on the same PR allows a forged or stale `#discussion_r` link to lower the unanchored open-findings count `U = max(0, N_open - A)`.
3. **`F15933A0` (`high` / `task`, P-021 C2 from `208-S` / `201-F`), `ED0AE060` (`high` / `task`, P-021 C2 from `208-S` / `201-F`), & `9C89DF42` (`medium` / `task`, P-021 C2 from `208-S` / `201-F`)**:
   * `runGateCopilotReview` in `internal/cli/cli.go` allows `--force`, `--enforcement disabled`, and `--gh <custom_binary>` without requiring an explicit operator authorization reason (`--operator-reason`) or writing a durable force-audit record (`ED0AE060`, `F15933A0`).
   * `github-pr-automation.instructions.md(.tmpl)` §1.9.6 item 6 contains the parenthetical `(or an audited --force override is recorded)`, which an agent under `DARK_MODE_ACTIVE` could misread as self-permission to invoke `--force` past a `COPILOT_REVIEW_BLOCK` without explicit operator authorization (`ED0AE060`).
   * `--repo` and `<pr>` arguments in `runGateCopilotReview` are not sanitized against trailing newlines or control characters before reaching audit output, and `RunGhReviewCheckContext` in `internal/gates/copilot_review.go` discards the primary GraphQL query error cause when falling back to REST and returning `VERIFY_FAILED` (`F15933A0`).
   * `RunGhSubprocessFunc` in `internal/gates/copilot_review.go` invokes bare `"gh"` with `cmd.Dir = cwd`, which on Windows resolves `.\gh.exe` or `.\gh.bat` from the working directory (`exec.LookPath` searches cwd on Windows), allowing a planted binary inside a checkout to forge gate results (`9C89DF42`).
4. **`C1177E75` (`medium` / `bug`, P-021 C2 from `225-S` / `218-F`)**:
   * In `internal/ops/reviewops.go` (`resolveBodyFile`), `review_record-result`'s `artifact_body_file` accepts any workspace-contained regular file up to 1 MiB that has no dot-prefixed path component (for example `secrets/prod.key`, `credentials.json`, or the target `plan_path` / `manifest_path` itself) and copies its contents verbatim into a tracked `docs/reviews/` artifact.
5. **`2E6761C1` (`high` / `task`, P-021 C2 from `208-S` / `201-F`), `F5E3A976` (`medium` / `task`, P-021 C2 from `208-S` / `201-F`), `1AD61D32` (`medium` / `task`, follow-up from `209-S` / `202-F`), & `BE43E5F1` (`high` / `task`, P-021 C2 from `208-S` / `201-F`)**:
   * `templates/instructions/github-pr-automation.instructions.md.tmpl` and `.github/instructions/github-pr-automation.instructions.md` §1.2 ("Timeout: If no Copilot review appears after 15 minutes (5 poll attempts), proceed without it") contradicts §1.9.4 Check 5, where `REVIEW_TIMEOUT` is a hard BLOCK whenever Copilot review is engaged (`2E6761C1`).
   * Pre-existing wording drift exists between `templates/instructions/github-pr-automation.instructions.md.tmpl` and `.github/instructions/github-pr-automation.instructions.md` across §1.1, §1.2, §1.3, §1.4 step 3, §1.7 heading, §1.8, §1.9.1 readiness query (which also omits `comments(last: 100)` and `reviews` `pageInfo`), §1.9.4 Check 5, and §1.10 (`F5E3A976`).
   * In sessions without `mcp_github_request_copilot_review`, `gh pr edit --add-reviewer` fails to register Copilot on `gh 2.81.0`, whereas the GraphQL `requestReviews` mutation with `botIds: ["BOT_kgDOCnlnWA"]` and `union: true` succeeds (`1AD61D32`).
   * `.github/workflows/ci.yml` does not run `gsd gate copilot-review` on `pull_request` events, leaving the P-018 gate enforced only by local agent invocation (`BE43E5F1`).

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR (Reconciled) | Originating Review-Thread / Comment ID |
|---|---|---|---|---|---|---|
| `3FC709F9` | `bug` / `high` | `201.002-T` (`201.003-T`, `201.005-T`, `201.006-T`, `201.008-T`) | `201-F` | `208-S` | `PR #509` (review `5467186306` on `d454290b`) | `PRRT_kwDORzpWpM6qsHAT` (`4227782571`), `PRRT_kwDORzpWpM6qsHA4` (`4227782621`), `PRRT_kwDORzpWpM6qsHBY` (`4227782662`) |
| `F373C349` | `task` / `medium` | `201.001-T`, `201.002-T` | `201-F` | `208-S` | `PR #511` (reconciled from `PR N/A` via sibling `208-S` entries `2E6761C1`/`5383C4C3`/`ED0AE060`) | `N/A` (pre-PR local review) |
| `5383C4C3` | `task` / `medium` | `201.001-T` | `201-F` | `208-S` | `PR #511` | `N/A` (threadless security and correctness personas, `208-S` cycle 6) |
| `F15933A0` | `task` / `high` | `201.004-T` | `201-F` | `208-S` | `PR #511` (reconciled from `PR N/A` via sibling `208-S` entries `2E6761C1`/`5383C4C3`/`ED0AE060`) | `N/A` (pre-PR local review finding) |
| `ED0AE060` | `task` / `high` | `201.004-T` | `201-F` | `208-S` | `PR #511` | `N/A` (threadless local review, `208-S` cycle 6) |
| `9C89DF42` | `task` / `medium` | `201.001-T` | `201-F` | `208-S` | `PR #511` | `N/A` (threadless security persona review, `208-S` cycle 6) |
| `C1177E75` | `bug` / `medium` | `218.002-T` | `218-F` | `225-S` | `PR #55` (merge commit `1428695` (`142869559213f22389fa0dbee5b73388b0220064`), closure PR #56 merge commit `c45e1d5`, reconciled from `PR N/A` via `docs/closure/225-S-218-F-post-merge-closure.md`) | `N/A` (pre-PR local review at HEAD `c81f6a3`, Security Reviewer finding P2) |
| `2E6761C1` | `task` / `high` | `201.006-T` | `201-F` | `208-S` | `PR #511` | `N/A` (threadless local Constitution review, `208-S` cycle 6) |
| `F5E3A976` | `task` / `medium` | `201.006-T` | `201-F` | `208-S` | `PR #511` (reconciled from `PR N/A` via sibling `208-S` entries `2E6761C1`/`5383C4C3`/`ED0AE060`) | `N/A` (pre-PR local review finding) |
| `1AD61D32` | `task` / `medium` | `202-F` closure | `202-F` | `209-S` | `PR #514`, `PR #515` | `N/A` (Copilot review finding on PR #515; `docs/compound/2026-10-12-requesting-copilot-review-via-graphql-bot-id.md`) |
| `BE43E5F1` | `task` / `high` | `201.001-T` | `201-F` | `208-S` | `PR #511` | `N/A` (threadless local review, `208-S` cycle 6) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across `.backlogit/stash.jsonl` for all entries touching `authorAssociation`, `Copilot-Review-Body-Disposition`, `trustedDispositions`, `ParseStructuredBodyFindings`, `discussion_r`, `runGateCopilotReview`, `ForceAuditRelPath`, `resolveBodyFile`, `artifact_body_file`, `requestReviews`, `botIds`, and `github-pr-automation`:

* **Outcome**: **`CLEAN DUPLICATE SCAN`** (no unreferenced duplicate stash entries outside the 11 in-scope entries).
* **Cross-entry overlap within the 11 in-scope entries consolidated cleanly**:
  * `3FC709F9` (PR #509 Copilot review finding on effective repository permission vs `authorAssociation`) and `F373C349` (pre-PR local review finding on effective write permission + `User`-typed `__typename` + anchored-item counting in the open-findings span) overlap on the disposition-marker effective-permission check and are folded together into Unit 1 (`224.001-T`), alongside the adjacent anchor-to-real-Copilot-thread-ID binding in `5383C4C3` (which carries `DISCOVERY-STATUS: AMBIGUOUS F373C349`).
  * `F15933A0` and `ED0AE060` (which carries `DISCOVERY-STATUS: AMBIGUOUS F15933A0`) both target the `gsd gate copilot-review` CLI bypass and audit surface (`--force`, `--enforcement disabled`, `--gh`, `--repo`/`<pr>` newline sanitization, and `VERIFY_FAILED` error cause preservation) and are folded together across Unit 2 (`224.002-T`), Unit 3 (`224.003-T`), and Unit 5 (`224.005-T`).
* **Adjacent stash entries verified distinct (out of scope for Batch 3)**:
  * `5A51B5F9` (cp1252 console encoding on Python print, superseded by Go CLI), `EEBD684A` (Copilot `rubber-duck` code-review spike/feature intake), and `AA7B7BB0` (archived in `225-S`) were inspected and confirmed distinct.

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Reconciled `PR N/A` across the 4 stash entries with missing PR numbers in place via `backlogit_stash_edit`:

* `F15933A0`, `F373C349`, and `F5E3A976`: reconciled `PR N/A` to **`PR #511`** using the sibling `208-S` stash entries (`2E6761C1`, `5383C4C3`, `ED0AE060`, `9C89DF42`, `BE43E5F1`).
* `C1177E75`: reconciled `PR N/A` to **`PR #55` (merge commit `1428695` (`142869559213f22389fa0dbee5b73388b0220064`), closure PR #56 merge commit `c45e1d5`)** using `docs/closure/225-S-218-F-post-merge-closure.md`.
* All `review-thread: N/A` fields on threadless local-review captures remain truthful terminal `N/A` records per P-021 C5/C6.

## 3. Options Considered & Chosen Direction

### 3.1 Effective-Permission Verification & Open-Findings Anchor Binding (`3FC709F9`, `F373C349`, `5383C4C3`)

* **Option A (Chosen)**:
  1. **Two-tier disposition-marker verification (`3FC709F9`, `F373C349`)**:
     * Retain `TrustedDispositionAssociations` (`OWNER`, `MEMBER`, `COLLABORATOR`) as a fast pre-filter so comments from `NONE`, `CONTRIBUTOR`, `FIRST_TIME_CONTRIBUTOR`, or `MANNEQUIN` are rejected without extra API calls.
     * Require the comment author to be a `User` (`__typename == "User"` in GraphQL, `user.type == "User"` in REST, and never a Copilot bot login or `Bot`/`Organization`/`Mannequin` type).
     * Require the comment author's effective repository permission to be in `TrustedDispositionPermissions = {"admin": true, "maintain": true, "write": true}`.
     * In `RunGhGraphQLReviewCheckContext` and `RunGhReviewCheckContext`, for each distinct candidate `User` login authoring a comment with a `Copilot-Review-Body-Disposition:` marker and `OWNER|MEMBER|COLLABORATOR` association (when `"author_permission"` / `"permission"` is not already embedded in the comment map), query `gh api repos/{owner}/{repo}/collaborators/{login}/permission` once per login and store the lowercase `.permission` string in `meta.AuthorPermissions[strings.ToLower(login)]`.
     * **Fail-closed on unverified permission**: If a candidate marker comment targets an undispositioned review with body findings and its author's permission lookup fails or is missing/unverifiable (`meta.PermissionVerificationFailed` or unknown permission in live `gh` runs), `EvaluateReviewPayload` returns `VERIFY_FAILED` (`Passed: false`). If the verified permission is `"read"`, `"triage"`, or `"none"`, the marker is ignored and the review remains `UNDISPOSITIONED_BODY_FINDINGS`. For deterministic offline unit tests that construct `ReviewMeta` directly without `AuthorPermissions`, `EvaluateReviewPayload` checks per-comment `"author_permission"` / `"permission"` and `meta.AuthorPermissions` first, and fails closed when `meta.RequireVerifiedPermission` is true (always set by `RunGhGraphQLReviewCheckContext` and `RunGhReviewCheckContext`, or when `meta.AuthorPermissions != nil` / `"author_permission"` is present).
  2. **Open-findings span anchored-item counting and real Copilot comment ID binding (`F373C349`, `5383C4C3`)**:
     * Fetch `databaseId` on `reviewThreads.nodes.comments.nodes` in `BuildGraphQLReviewThreadsQuery` and `BuildGraphQLThreadCommentsQuery`, and populate `"database_id"` on every normalized inline comment in `ParseGraphQLReviewThreadsResponse` (and REST `idString(c["id"])`).
     * In `ParseStructuredBodyFindingsWithAnchors(reviewID, author, body string, validCopilotCommentDBIDs map[string]bool)`, parse `(\d+)\s+open\s+findings?` (`N_open >= 1`), bounded by the next section header (`<summary>\s*<strong>` or `### ` heading) or EOF.
     * Extract distinct finding items (nested `<details>` blocks or top-level bullet items) within that span (`F373C349` — counting items rather than raw `#discussion_r` occurrences so multiple links inside one item cannot over-count).
     * An item counts as anchored only if it contains a `#discussion_r(\d+)` anchor whose `<id>` is present in `validCopilotCommentDBIDs` (when `validCopilotCommentDBIDs != nil`, which `EvaluateReviewPayload` builds from all Copilot-authored inline comments on the PR; when `validCopilotCommentDBIDs == nil` in standalone unit calls, any syntactic `#discussion_r(\d+)` on the item counts). When `U = max(0, N_open - A_valid) > 0`, emit `U` blocking `review_body` findings for the unanchored open findings.
* **Option B**: Rely on GraphQL `viewerPermission` only. Rejected because `viewerPermission` reports the permission of the token running `gsd gate copilot-review`, not the permission of the PR comment author who posted `Copilot-Review-Body-Disposition`.

### 3.2 CLI, Force-Audit, and Safe `gh` Binary Hardening (`F15933A0`, `ED0AE060`, `9C89DF42`)

* **Option A (Chosen)**:
  1. **Safe `gh` binary resolution (`9C89DF42`)**:
     * Implement `ResolveSafeGhBinary(customGh, workspace string) (string, error)` in `internal/gates/copilot_review.go`.
     * When `customGh != ""`, require `filepath.IsAbs(customGh)`, resolve symlinks (`filepath.EvalSymlinks`), verify regular file mode, and refuse any path inside `workspace` or `os.Getwd()`.
     * When `customGh == ""`, iterate `filepath.SplitList(os.Getenv("PATH"))`, skipping empty entries, `.`, relative paths, and any directory inside `workspace` or `os.Getwd()`, and locate the `gh` executable (`gh` on POSIX; `gh.exe`, `gh.cmd`, `gh.bat` on Windows).
     * Wire `ResolveSafeGhBinary` into `RunGhSubprocessFunc` and add a context key / parameter for `--gh <customGh>` so a planted `./gh` or `.\gh.exe` in the working directory is never executed.
  2. **Preserve primary GraphQL error cause in `VERIFY_FAILED` (`F15933A0`)**:
     * In `RunGhReviewCheckContext`, retain `gqlErr` from `RunGhGraphQLReviewCheckContext` and append `; primary GraphQL error: <gqlErr>` to every `VERIFY_FAILED` summary emitted by the REST fallback.
  3. **Input validation and mandatory operator-authorized audit trail (`F15933A0`, `ED0AE060`)**:
     * Validate `<pr>` with `ValidatePRNumberArg` and `--repo` with `ValidateRepoSlug` (rejecting any newline, control character, whitespace, or invalid `owner/name` slug with exit 2).
     * Require `--operator-reason <reason>` (non-empty, >= 5 non-whitespace chars, no control chars) whenever `--force`, `--enforcement disabled`, or `--gh <path>` is passed to `gsd gate copilot-review`; refuse with exit 2 when absent.
     * Write a durable single-line JSONL record via `AppendCopilotReviewForceAudit` (`.gsd/gates/copilot-review-force.jsonl`) whenever `--force`, `--enforcement disabled`, or `--gh` is used; fail closed (exit 1) if the audit write fails.
     * Remove `(or an audited --force override is recorded)` from `github-pr-automation.instructions.md(.tmpl)` §1.9.6 item 6 and P-018's dark-mode clause so dark mode can never self-authorize `--force`.

### 3.3 Review-Recorder `artifact_body_file` Read-Source Containment (`C1177E75`)

* **Option A (Chosen)**:
  * Harden `resolveBodyFile(root, bodyFile, planPath, manifestPath, artifactPath string) (string, error)` in `internal/ops/reviewops.go`:
    1. Resolve `realRoot` and `abs, rel, err := containedRel(realRoot, root, bodyFile)`.
    2. Verify via `os.Lstat(abs)` that the target is a regular file (`info.Mode().IsRegular()`).
    3. Enforce an extension allow-list: `strings.ToLower(path.Ext(rel))` must be `.md` or `.txt` with a non-empty stem (`len(path.Base(rel)) > len(ext)`).
    4. Enforce a directory prefix allow-list: `rel` must either be under the configured `<docs.root>/` (from `.gsd/config.yaml`, default `docs/`, with `rejectDotComponents(rel)`), OR under `.gsd/review-scratch/` or `.gsd/scratch/` (with no dot-prefixed segments after `.gsd/`).
    5. Reject collisions with `planPath`, `manifestPath`, or `artifactPath` (both by normalized `rel` equality and `os.SameFile` against `planAbs`/`manifestAbs`), returning `ErrPathEscape` (`PATH_REJECTED`).

### 3.4 PR-Automation Template/Mirror Reconciliation, `requestReviews` Fallback, and CI Enforcement (`2E6761C1`, `F5E3A976`, `1AD61D32`, `BE43E5F1`)

* **Option A (Chosen)**:
  1. Reconcile `templates/instructions/github-pr-automation.instructions.md.tmpl` and `.github/instructions/github-pr-automation.instructions.md` so both files carry identical semantics and zero template/mirror drift across §1.1 (`requestReviews` GraphQL mutation with `botIds: ["BOT_kgDOCnlnWA"]` and `union: true` as the CLI fallback when `mcp_github_request_copilot_review` is unavailable), §1.2 (explicitly distinguishing engaged Copilot review where a 15-minute timeout causes `REVIEW_TIMEOUT` BLOCK under P-018 vs unengaged advisory shadow review), §1.4 step 3, §1.6.1 step 4 (`User`-typed author with verified `write`/`maintain`/`admin` permission), §1.7 heading, §1.8, §1.9.1 readiness query (including `comments(last: 100)` with `databaseId`, `body`, `author { login __typename }`, `authorAssociation` and `reviews` `pageInfo { hasPreviousPage startCursor }`), §1.9.4 Check 5, §1.9.6 item 6, and §1.10.
  2. Add a `copilot-review` job to `.github/workflows/ci.yml` on `pull_request` events (building `gsd` and running `gsd gate copilot-review "${{ github.event.pull_request.number }}" --repo "${{ github.repository }}" --enforcement "${{ vars.COPILOT_REVIEW_GATE_ENFORCEMENT || 'auto' }}"`, gated by `continue-on-error: ${{ vars.COPILOT_REVIEW_GATE_REQUIRED != 'true' }}`, and wired into `ci-gate`'s `needs:` list), document it in `docs/design-docs/ci-required-check-operator-guide.md`, and update `.gsd/harness-manifest.yaml` checksums.

## 4. Decomposition & Sequencing Decision

Decompose Feature `224-F` (`CAP-C1: Copilot-Review Gate Hardening, Effective-Permission Marker Verification, CI Enforcement, and Review-Recorder Input Containment`) into 5 `size: M` tasks under Shipment `231-S` (which depends on `230-S` via `blocks`):

1. **`224.001-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`)**: Effective-permission disposition-marker verification (`write`/`maintain`/`admin`, fail-closed), `User`-typed author filtering (`__typename == "User"`), and open-findings span anchored-item counting & real Copilot comment `databaseId` binding in `internal/gates/copilot_review.go` and `internal/gates/gates_test.go` (`3FC709F9`, `F373C349`, `5383C4C3`).
2. **`224.002-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`, depends on `224.001-T`)**: Safe `gh` binary resolution outside cwd/workspace (`ResolveSafeGhBinary`), primary GraphQL error cause preservation in `VERIFY_FAILED`, `--repo`/`<pr>` control-character rejection (`ValidateRepoSlug`, `ValidatePRNumberArg`), and `AppendCopilotReviewForceAudit` in `internal/gates/copilot_review.go`, `internal/gates/force_audit.go`, and `internal/gates/gates_test.go` (`9C89DF42`, `F15933A0`, `ED0AE060`).
3. **`224.003-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`, depends on `224.002-T`)**: CLI `gsd gate copilot-review` `--operator-reason` enforcement and mandatory audit logging for `--force`, `--enforcement disabled`, and `--gh` in `internal/cli/cli.go` and `internal/cli/cli_test.go` (`F15933A0`, `ED0AE060`, `9C89DF42`).
4. **`224.004-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`)**: Review-recorder `artifact_body_file` read-source allow-list (`.md`/`.txt` under `<docs.root>/` or `.gsd/scratch/`, target `plan_path`/`manifest_path`/`artifact_path` refusal) in `internal/ops/reviewops.go`, `internal/ops/reviewrecord.go`, `internal/ops/reviewops_test.go`, and `internal/ops/reviewrecord_test.go` (`C1177E75`).
5. **`224.005-T` (`harness-surface:none`, `size: M`, `complexity: low`, depends on `224.001-T`, `224.003-T`)**: `github-pr-automation.instructions.md(.tmpl)` and `workflow-policies.md(.tmpl)` reconciliation (`2E6761C1`, `F5E3A976`, `1AD61D32`, `ED0AE060`, `3FC709F9`), `.github/workflows/ci.yml` `copilot-review` PR check job and `docs/design-docs/ci-required-check-operator-guide.md` update (`BE43E5F1`), and `.gsd/harness-manifest.yaml` checksums.
