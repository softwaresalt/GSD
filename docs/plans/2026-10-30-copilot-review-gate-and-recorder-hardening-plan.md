---
title: "Copilot-Review Gate Hardening, Effective-Permission Marker Verification, CI Enforcement, and Review-Recorder Input Containment Plan"
description: "Deliver effective-permission disposition-marker verification (write/maintain/admin, fail-closed), User-typed author filtering (__typename == User), and open-findings span anchored-item & real Copilot comment databaseId binding (3FC709F9, F373C349, 5383C4C3); safe gh binary resolution outside cwd/workspace, primary GraphQL error cause preservation in VERIFY_FAILED, and force-audit input sanitization (9C89DF42, F15933A0, ED0AE060); CLI --operator-reason enforcement and mandatory audit logging for --force, --enforcement disabled, and --gh (F15933A0, ED0AE060, 9C89DF42); review-recorder artifact_body_file read-source allow-list (.md/.txt under docs root or .gsd/scratch, target plan/manifest/artifact refusal) (C1177E75); and github-pr-automation template/mirror alignment, P-018 policy update, CI copilot-review PR check, and manifest checksums (2E6761C1, F5E3A976, 1AD61D32, BE43E5F1)"
doc_type: plan
date: 2026-10-30
plan_id: "copilot-review-gate-and-recorder-hardening"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 1
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "224-F"
shipment_id: "231-S"
deliberation_path: "docs/decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md covering stash entries 3FC709F9, F373C349, 5383C4C3, F15933A0, ED0AE060, 9C89DF42, C1177E75, 2E6761C1, F5E3A976, 1AD61D32, and BE43E5F1"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/review-history/2026-10-30-copilot-review-gate-and-recorder-hardening-plan-review-attempt-01.md"
review_manifest: docs/reviews/2026-10-30-copilot-review-gate-and-recorder-hardening-plan-review.md
---

# Implementation Plan: Copilot-Review Gate Hardening, Effective-Permission Marker Verification, CI Enforcement, and Review-Recorder Input Containment (`231-S` / `224-F`)

## Problem Frame

Eleven deferred scope expansions and follow-ups (`3FC709F9`, `F373C349`, `5383C4C3`, `F15933A0`, `ED0AE060`, `9C89DF42`, `C1177E75`, `2E6761C1`, `F5E3A976`, `1AD61D32`, and `BE43E5F1`) from shipments `208-S` (`201-F`, PR #509 and PR #511), `209-S` (`202-F`, PR #514 and PR #515), and `225-S` (`218-F`, PR #55) were deliberated in `docs/decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md` (`CAP-C1`, Batch 3 of 3):

1. **`3FC709F9` (`high` / `bug`), `F373C349` (`medium` / `task`), & `5383C4C3` (`medium` / `task`)**:
   * In `internal/gates/copilot_review.go` (`trustedDispositions`), `Copilot-Review-Body-Disposition: <review_id>` markers are accepted whenever `authorAssociation` is in `OWNER`, `MEMBER`, or `COLLABORATOR`. Those affiliation values also match repository members or outside collaborators who hold only `read` or `triage` permission, and `trustedDispositions` does not require the comment author's GraphQL `__typename` (or REST `user.type`) to be `"User"`.
   * In addition, `ParseStructuredBodyFindings` does not parse `(\d+)\s+open\s+findings?` spans by counting distinct anchored finding items (`F373C349`) and binding each item's `#discussion_r<id>` anchor to a real Copilot-authored inline review thread comment `databaseId` (or REST `id`) on the same PR (`5383C4C3`), allowing a forged or stale `#discussion_r` link to lower the unanchored open-findings count.
2. **`9C89DF42` (`medium` / `task`), `F15933A0` (`high` / `task`), & `ED0AE060` (`high` / `task`)**:
   * `RunGhSubprocessFunc` in `internal/gates/copilot_review.go` executes bare `"gh"` with `cmd.Dir = cwd`. On Windows, `exec.LookPath` searches the current working directory (or relative `PATH` entries), so a planted `.\gh.exe` or `.\gh.bat` in a checkout can forge gate output (`9C89DF42`).
   * `RunGhReviewCheckContext` discards the primary GraphQL query error cause when falling back to REST and returning `VERIFY_FAILED`, and `--repo` / `<pr>` CLI arguments are not validated against trailing newlines or control characters (`F15933A0`).
   * `runGateCopilotReview` in `internal/cli/cli.go` allows `--force`, `--enforcement disabled`, and `--gh <custom_binary>` without requiring an explicit operator authorization flag (`--operator-reason <reason>`) or recording a durable JSONL audit entry in `.gsd/gates/copilot-review-force.jsonl`, and `github-pr-automation.instructions.md(.tmpl)` §1.9.6 item 6 includes `(or an audited --force override is recorded)`, which could be misread by a dark-mode agent as self-permission to bypass a `COPILOT_REVIEW_BLOCK` (`ED0AE060`, `F15933A0`).
3. **`C1177E75` (`medium` / `bug`)**:
   * `resolveBodyFile` in `internal/ops/reviewops.go` accepts any non-dot-prefixed regular file anywhere in the workspace (such as `secrets/prod.key`, `credentials.json`, root-level files, or the target `plan_path` / `manifest_path` itself) as `artifact_body_file` and copies its bytes verbatim into a tracked `docs/reviews/` artifact.
4. **`2E6761C1` (`high` / `task`), `F5E3A976` (`medium` / `task`), `1AD61D32` (`medium` / `task`), & `BE43E5F1` (`high` / `task`)**:
   * `templates/instructions/github-pr-automation.instructions.md.tmpl` and `.github/instructions/github-pr-automation.instructions.md` have contradictory §1.2 Timeout wording vs §1.9.4 Check 5 `REVIEW_TIMEOUT` BLOCK (`2E6761C1`), template/mirror wording drift across §1.1, §1.2, §1.3, §1.4 step 3, §1.7 heading, §1.8, §1.9.1 readiness query (missing `comments(last: 100)` and `reviews` `pageInfo`), §1.9.4 Check 5, and §1.10 (`F5E3A976`), and lack the `requestReviews` GraphQL mutation (`botIds: ["BOT_kgDOCnlnWA"]`, `union: true`) CLI fallback in §1.1 (`1AD61D32`).
   * `.github/workflows/ci.yml` lacks a `copilot-review` PR check job wired into `ci-gate` and documented in `docs/design-docs/ci-required-check-operator-guide.md` (`BE43E5F1`).

## Requirements & Traceability Matrix

| Requirement ID | Source Stash | Description | Target Unit(s) |
|---|---|---|---|
| **R1** | `3FC709F9`, `F373C349` | Require `Copilot-Review-Body-Disposition` marker authors to be `User`-typed (`__typename == "User"` / `user.type == "User"`), hold `OWNER`, `MEMBER`, or `COLLABORATOR` affiliation, AND have verified effective repository permission `write`, `maintain`, or `admin` (via `ReviewMeta.AuthorPermissions`, per-comment `"author_permission"`/`"permission"`, or `gh api repos/{owner}/{repo}/collaborators/{username}/permission`), failing closed (`VERIFY_FAILED`) when permission cannot be verified for a candidate marker on an undispositioned review | Unit 1 (`224.001-T`) |
| **R2** | `F373C349`, `5383C4C3` | Fetch `databaseId` on `reviewThreads.nodes.comments.nodes` in `BuildGraphQLReviewThreadsQuery` and `BuildGraphQLThreadCommentsQuery`; parse `(\d+)\s+open\s+findings?` spans by counting distinct finding items rather than raw `#discussion_r` substrings (`F373C349`), and bind each item's `#discussion_r(\d+)` anchor to a real Copilot-authored inline review thread comment `databaseId` (or REST `id`) on the same PR (`5383C4C3`) | Unit 1 (`224.001-T`) |
| **R3** | `9C89DF42`, `F15933A0`, `ED0AE060` | Implement `ResolveSafeGhBinary(customGh, workspace string)` in `internal/gates/copilot_review.go` refusing relative paths and any binary inside `workspace` or `cwd`; preserve primary `gqlErr` in `RunGhReviewCheckContext` `VERIFY_FAILED` summaries; add `ValidateRepoSlug`, `ValidatePRNumberArg`, and `AppendCopilotReviewForceAudit` (`.gsd/gates/copilot-review-force.jsonl`) in `internal/gates/force_audit.go` | Unit 2 (`224.002-T`) |
| **R4** | `F15933A0`, `ED0AE060`, `9C89DF42` | Harden `runGateCopilotReview` in `internal/cli/cli.go`: validate `<pr>` and `--repo` against newlines/control chars (exit 2), require `--operator-reason <reason>` whenever `--force`, `--enforcement disabled`, or `--gh <path>` is used (exit 2 when missing), resolve custom `--gh` via `ResolveSafeGhBinary`, and durably record an audit entry via `AppendCopilotReviewForceAudit` (failing closed with exit 1 if the audit write fails) | Unit 3 (`224.003-T`) |
| **R5** | `C1177E75` | Restrict `resolveBodyFile` in `internal/ops/reviewops.go` (and `internal/ops/reviewrecord.go`) to regular `.md` or `.txt` files under the configured `<docs.root>/` (with `rejectDotComponents`) or `.gsd/scratch/` / `.gsd/review-scratch/`, and reject `plan_path`, `manifest_path`, and `artifact_path` as `artifact_body_file` sources (`PATH_REJECTED`) | Unit 4 (`224.004-T`) |
| **R6** | `2E6761C1`, `F5E3A976`, `1AD61D32`, `ED0AE060`, `3FC709F9`, `BE43E5F1` | Reconcile `templates/instructions/github-pr-automation.instructions.md.tmpl` and `.github/instructions/github-pr-automation.instructions.md` (§1.1 `requestReviews` `botIds` fallback, §1.2 `REVIEW_TIMEOUT` BLOCK when engaged, §1.4 step 3, §1.6.1 step 4 effective permission, §1.7 heading, §1.8, §1.9.1 readiness query `comments` + `reviews.pageInfo`, §1.9.4 Check 5, §1.9.6 item 6 removal of self-authorized `--force`, §1.10), update `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` (P-018), add `copilot-review` PR check job to `.github/workflows/ci.yml` and `docs/design-docs/ci-required-check-operator-guide.md`, and update `.gsd/harness-manifest.yaml` checksums | Unit 5 (`224.005-T`) |

## Implementation Units

### Unit 1 (`224.001-T`): Effective-Permission Disposition-Marker Verification (`write`/`maintain`/`admin`, Fail-Closed), `User`-Typed Author Filtering, and Open-Findings Span Anchored-Item & Real Copilot Thread-ID Binding

* **Source Stash IDs**: `3FC709F9` (`high` / `bug`), `F373C349` (`medium` / `task`), `5383C4C3` (`medium` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files / Target Files**:
  * `internal/gates/copilot_review.go`
  * `internal/gates/gates_test.go`
* **Changes Required**:
  1. **`internal/gates/copilot_review.go` — Effective-permission & `User`-typed author verification (`3FC709F9`, `F373C349`)**:
     * Define exported maps `TrustedDispositionAssociations = map[string]bool{"OWNER": true, "MEMBER": true, "COLLABORATOR": true}` and `TrustedDispositionPermissions = map[string]bool{"admin": true, "maintain": true, "write": true}`.
     * Extend `ReviewMeta` with:
       * `AuthorPermissions map[string]string` (lowercase login -> lowercase permission `"admin"`, `"maintain"`, `"write"`, `"triage"`, `"read"`, `"none"`),
       * `RequireVerifiedPermission bool` (set `true` by `RunGhGraphQLReviewCheckContext`, `RunGhReviewCheckContext`, or whenever `AuthorPermissions != nil`),
       * `PermissionVerificationFailed bool` and `PermissionVerificationError string`.
     * Update `BuildGraphQLReviewThreadsQuery` `comments` selection to fetch `author { __typename login }`.
     * In `RunGhGraphQLReviewCheckContext`, record `"author_type": typeName` (`asMap(n["author"])["__typename"]`) on each `meta.IssueComments` map. In `RunGhReviewCheckContext` (REST fallback), record `"author_type"` from `asMap(ic["user"])["type"]`.
     * Implement `isUserTypedCommentAuthor(ic map[string]any) bool`:
       * Extract login via `extractAuthorLogin(ic)`. If `login == ""` or `isCopilotAuthor(login)` or `strings.HasSuffix(strings.ToLower(login), "[bot]")`, return `false`.
       * Check explicit type fields: `ic["author_type"]`, `asMap(ic["author"])["__typename"]`, `asMap(ic["author"])["type"]`, `asMap(ic["user"])["type"]`. If any is present and non-empty, require `strings.EqualFold(strings.TrimSpace(t), "User")` (rejecting `"Bot"`, `"Mannequin"`, `"Organization"`, `"EnterpriseUserAccount"`).
     * Implement `resolveCommentAuthorPermission(ic map[string]any, meta ReviewMeta) (perm string, verified bool)`:
       * Check per-comment `"author_permission"` or `"permission"` string on `ic` first; if non-empty, return `strings.ToLower(strings.TrimSpace(p)), true`.
       * Check `meta.AuthorPermissions[strings.ToLower(extractAuthorLogin(ic))]`; if non-empty, return `strings.ToLower(strings.TrimSpace(p)), true`.
       * Never implicitly grant `"write"` when permission metadata is absent: if neither per-comment `"author_permission"`/`"permission"` nor `meta.AuthorPermissions[login]` is present, return `"", false` so `EvaluateReviewPayload` enforces the same strict fail-closed authorization contract in both production and hermetic unit tests.
     * Implement `queryCollaboratorPermissions(ctx context.Context, owner, name, workspace string, issueComments []map[string]any, reviews []map[string]any) (map[string]string, error)`:
       * Identify candidate `User`-typed authors whose comments carry a `dispositionMarkerRe` match and have `authorAssociation` in `TrustedDispositionAssociations`.
       * If no completed Copilot review has body findings, skip network calls (return empty map, `nil`).
       * For each distinct candidate `login` (when `"author_permission"` / `"permission"` is not already present on `ic`), invoke `runGh(ctx, []string{"gh", "api", fmt.Sprintf("repos/%s/%s/collaborators/%s/permission", owner, name, login)}, workspace, 30*time.Second)`, parse JSON `.permission` (or `.user.permissions`), and record `perms[strings.ToLower(login)] = strings.ToLower(perm)`. If any lookup fails or returns an empty/non-string `.permission`, return an error describing the failure so the caller records `meta.PermissionVerificationFailed = true` and `meta.PermissionVerificationError = err.Error()`.
     * In `EvaluateReviewPayload`:
       * Evaluate `trustedDispositionsWithMeta(meta)` returning `(dispositioned map[string]bool, unverifiedTargetIDs map[string]bool)`.
       * A comment dispositions its named review IDs only when: (a) `isUserTypedCommentAuthor(ic)` is `true`, (b) `TrustedDispositionAssociations[assoc]` is `true`, and (c) `perm, verified := resolveCommentAuthorPermission(ic, meta)` has `verified && TrustedDispositionPermissions[perm]`.
       * If `(a)` and `(b)` hold and `!verified` (or `meta.PermissionVerificationFailed`), record the comment's marker review IDs in `unverifiedTargetIDs`.
       * If any completed Copilot review has undispositioned body findings and its ID is in `unverifiedTargetIDs` (or `meta.PermissionVerificationFailed` is `true` while undispositioned body findings remain), return `verifyFailed(prNumber, head, fmt.Sprintf("PR #%d: unable to verify effective repository permission (write/maintain/admin) for Copilot-Review-Body-Disposition marker author: %s", prNumber, meta.PermissionVerificationError))`!
  2. **`internal/gates/copilot_review.go` — Open-findings span anchored-item counting & real Copilot comment `databaseId` binding (`F373C349`, `5383C4C3`)**:
     * Update `BuildGraphQLReviewThreadsQuery` (`reviewThreads.nodes.comments.nodes`) and `BuildGraphQLThreadCommentsQuery` (`comments.nodes`) to request `databaseId` alongside `id`, `body`, `path`, `line`, `author { login }`.
     * In `ParseGraphQLReviewThreadsResponse`, set `"database_id": idString(cNode["databaseId"])` on each comment map.
     * Add compiled regexes:
       * `openFindingsHeadlineRe = regexp.MustCompile(`(?im)(?:\*\*|<strong>)?\s*(\d+)\s+open\s+findings?\s*(?:\*\*|</strong>)?`)`
       * `openFindingsSectionStopRe = regexp.MustCompile(`(?im)(?:<summary\b[^>]*>\s*<strong>|^[ ]{0,3}#{1,6}[ \t])`)`
       * `discussionAnchorRe = regexp.MustCompile(`(?i)#discussion_r(\d+)\b`)`
     * Implement `ParseStructuredBodyFindingsWithAnchors(reviewID, author, body string, validCopilotCommentDBIDs map[string]bool) []CopilotFinding` (and have `ParseStructuredBodyFindings(reviewID, author, body)` call `ParseStructuredBodyFindingsWithAnchors(reviewID, author, body, nil)`):
       * In addition to `previouslyMissedRe`, `sectionHeadingRe`, and `structuredBodyFindingRe`, check `openFindingsHeadlineRe.FindStringSubmatchIndex(body)`.
       * When `N_open >= 1`:
         * Slice the open-findings span from the end of the headline match up to the first `openFindingsSectionStopRe` match (or `len(body)`).
         * Extract distinct finding items in the span via `nestedDetailsItems(span)` (if non-empty) else `bulletItems(span)` (`F373C349` — counting distinct finding items, never raw `#discussion_r` substring occurrences or continuation lines).
         * For each item, extract all `discussionAnchorRe.FindAllStringSubmatch(itemRaw, -1)`. An item is **validly anchored** if it contains at least one `#discussion_r<id>` where either `validCopilotCommentDBIDs == nil` OR `validCopilotCommentDBIDs[id]` is `true` (`5383C4C3`).
         * Compute `unanchoredCount := max(0, N_open - anchoredItems)`. When `unanchoredCount > 0`, emit `unanchoredCount` blocking `CopilotFinding` records (`Source: "review_body"`, `IsBlocking: true`) for the unanchored items (or synthetic unanchored open-finding summaries when the span has fewer items than `N_open`).
     * In `EvaluateReviewPayload`, build `validCopilotCommentDBIDs := map[string]bool{}` from all Copilot-authored inline `comments` (collecting `idString(c["database_id"])` and `idString(c["id"])` when numeric) and pass `validCopilotCommentDBIDs` to `ParseStructuredBodyFindingsWithAnchors`.
  3. **`internal/gates/gates_test.go`**:
     * Update `issueComment` test helper to supply explicit `"author_type": "User"` and `"author_permission": "write"` (when `assoc` is in `OWNER|MEMBER|COLLABORATOR`), and update `ghFake` to handle `repos/o/r/collaborators/<login>/permission` (defaulting to `{"permission":"write"}` unless configured in `f.collabPerms map[string]string` or `f.collabFail bool`), keeping production `EvaluateReviewPayload` free of any implicit-permission fallback.
     * Add `TestEffectivePermissionDispositionMarkerVerification` covering:
       * `MEMBER` or `COLLABORATOR` with `"read"` or `"triage"` permission does NOT clear `UNDISPOSITIONED_BODY_FINDINGS` (`3FC709F9`, `F373C349`);
       * `MEMBER`, `COLLABORATOR`, or `OWNER` with `"write"`, `"maintain"`, or `"admin"` permission DOES clear `UNDISPOSITIONED_BODY_FINDINGS`;
       * Omitted/unverified permission metadata or collaborator permission lookup failure fails closed with `VERIFY_FAILED` when an undispositioned body finding has a candidate marker (`3FC709F9`);
       * Non-`User` `__typename` (`"Bot"`, `"Mannequin"`, `"Organization"`) or Copilot login is rejected even with `MEMBER` association and `"write"` permission (`F373C349`).
     * Add `TestOpenFindingsSpanAnchoredItemsAndThreadIDBinding` covering:
       * `2 open findings` with 1 item containing two `#discussion_r101 #discussion_r101` links counts as 1 anchored item (`U = 1` blocking finding), not 2 (`F373C349`);
       * `1 open finding` with a forged/stale `#discussion_r999999` not present in the PR's Copilot inline thread comments (`databaseId: 101`) is rejected and blocks as `UNDISPOSITIONED_BODY_FINDINGS` (`5383C4C3`);
       * `1 open finding` with `#discussion_r101` matching a real Copilot inline thread comment (`databaseId: 101`) counts as anchored (`U = 0`) (`5383C4C3`).
* **Verification**:
  * `go test -v ./internal/gates -run "TestEffectivePermission|TestOpenFindingsSpan|TestEvaluateBodyFinding|TestGraphQL|TestREST"`

### Unit 2 (`224.002-T`): Safe `gh` Binary Resolution (`9C89DF42`), Underlying Error Cause Preservation in `VERIFY_FAILED` (`F15933A0`), and Force-Audit Input Validation (`F15933A0`, `ED0AE060`)

* **Source Stash IDs**: `9C89DF42` (`medium` / `task`), `F15933A0` (`high` / `task`), `ED0AE060` (`high` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `224.001-T` (`blocks`)
* **Files / Target Files**:
  * `internal/gates/copilot_review.go`
  * `internal/gates/force_audit.go`
  * `internal/gates/gates_test.go`
* **Changes Required**:
  1. **`internal/gates/copilot_review.go` — Safe `gh` binary resolution (`9C89DF42`)**:
     * Implement `ResolveSafeGhBinary(customGh, workspace string) (string, error)`:
       * Reject any `customGh` containing control characters (`r < 0x20 || r == 0x7f`).
       * Resolve canonical `cwd` (`os.Getwd()` + `filepath.EvalSymlinks`) and canonical `wsAbs` (`filepath.Abs(workspace)` + `filepath.EvalSymlinks`).
       * Helper `isInsideDir(candAbs, dirAbs string) bool`: checks whether `candAbs` is equal to or nested inside `dirAbs` using `filepath.Rel` (case-insensitive on Windows).
       * When `customGh != ""`:
         * Require `filepath.IsAbs(customGh)` (refusing relative paths such as `./gh`, `.\gh.exe`, `bin/gh`).
         * Resolve `realBin, err := filepath.EvalSymlinks(customGh)` and `st, err := os.Stat(realBin)`. Require `st.Mode().IsRegular()`.
         * Refuse if `isInsideDir(realBin, cwd)` or `isInsideDir(realBin, wsAbs)`.
         * Return `realBin, nil`.
       * When `customGh == ""`:
         * Split `os.Getenv("PATH")` via `filepath.SplitList`.
         * For each `dir` in `PATH`: skip empty `dir`, `"."`, any `!filepath.IsAbs(dir)`, and any `dir` whose `filepath.EvalSymlinks` resolves inside `cwd` or `wsAbs`.
         * Candidate executable names: on Windows (`runtime.GOOS == "windows"`), `[]string{"gh.exe", "gh.cmd", "gh.bat", "gh"}`; on POSIX, `[]string{"gh"}`.
         * For each candidate in `dir`, if `os.Stat` + `filepath.EvalSymlinks` resolves to a regular file outside `cwd` and `wsAbs` (and with `0o111` execute bit on non-Windows), return that absolute path.
         * If no safe `gh` binary is found on `PATH`, return an error refusing fallback to current working directory.
     * Add `WithCustomGhBinary(ctx context.Context, ghPath string) context.Context` and `CustomGhBinaryFromContext(ctx context.Context) string`.
     * Keep `ResolveSafeGhBinary` inside the default `RunGhSubprocessFunc` implementation (not in `runGh`), so when `args[0] == "gh"` or `CustomGhBinaryFromContext(ctx) != ""`, the default `RunGhSubprocessFunc` resolves `args[0]` via `ResolveSafeGhBinary(CustomGhBinaryFromContext(ctx), cwd)` before `exec.CommandContext`, while hermetic unit tests that swap `RunGhSubprocessFunc` never touch the host `PATH`.
  2. **`internal/gates/copilot_review.go` — Preserve primary GraphQL error cause in `VERIFY_FAILED` (`F15933A0`)**:
     * In `RunGhReviewCheckContext(ctx, prNumber, repo, workspace, requireCopilotReview)`:
       * Capture `gqlRes, gqlErr := RunGhGraphQLReviewCheckContext(ctx, prNumber, repo, workspace, requireCopilotReview)`.
       * In `fail := func(format string, a ...any) ReviewCheckResult`, format the message with the primary `gqlErr` included: `fmt.Sprintf("REST fallback failed closed: %s (primary GraphQL error: %v)", fmt.Sprintf(format, a...), gqlErr)`.
       * Also include `(primary GraphQL error: %v)` when the REST fallback refuses because Copilot inline review comments are present (`REST fallback cannot verify inline review thread resolution (GraphQL is required; primary GraphQL error: %v); Copilot inline review comments are present.`).
  3. **`internal/gates/copilot_review.go` & `internal/gates/force_audit.go` — Strict `--repo` / `<pr>` validation and Copilot-review audit log (`F15933A0`, `ED0AE060`)**:
     * Implement `ValidateRepoSlug(repo string) error` in `internal/gates/copilot_review.go`:
       * Reject empty string or any rune `r < 0x20 || r == 0x7f` or any whitespace (`unicode.IsSpace(r)`), specifically preventing a trailing `\n` or `\r` from passing validation.
       * Require exact match against `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$` where neither owner nor name is `"."` or `".."`.
     * Implement `ValidatePRNumberArg(prStr string) (int, error)` in `internal/gates/copilot_review.go`:
       * Require `prStr != ""` and every rune in `prStr` to be an ASCII digit `'0' <= r && r <= '9'` (rejecting any leading/trailing newline, space, sign, or control character).
       * Parse with `strconv.Atoi(prStr)` and require `n >= 1`.
     * Implement `ValidateOperatorReason(reason string) error` in `internal/gates/force_audit.go`:
       * Reject any control character (`r < 0x20 || r == 0x7f`) and require `len(strings.TrimSpace(reason)) >= 5`.
     * In `internal/gates/force_audit.go`, add `CopilotReviewForceAuditRelPath = ".gsd/gates/copilot-review-force.jsonl"` and `AppendCopilotReviewForceAudit(workspace string, record map[string]any) (string, error)` (sharing a common `appendAuditJSONL(workspace, relPath string, record map[string]any)` helper with `AppendForceAudit` that also rejects any string value in `record` containing raw `\n`, `\r`, or `\x00` and verifies that `bytes.Count(line, []byte("\n")) == 0` before appending `'\n'`).
  4. **`internal/gates/gates_test.go`**:
     * Add `TestResolveSafeGhBinaryRejectsCwdAndWorkspacePlant` (`9C89DF42`): plant a fake `gh` / `gh.exe` in `workspace` and `cwd`, prepend `.` and `workspace` to `PATH`, and verify `ResolveSafeGhBinary` skips them and refuses relative `--gh ./gh` or workspace-interior `--gh <ws>/gh.exe`, while accepting a verified binary in an external `t.TempDir()` on `PATH`.
     * Add `TestRunGhReviewCheckPreservesGraphQLErrorCauseInVerifyFailed` (`F15933A0`).
     * Add `TestValidateRepoSlugAndPRNumberRejectNewlinesAndControlChars` (`F15933A0`).
     * Add `TestAppendCopilotReviewForceAuditSingleLineContainment` (`F15933A0`, `ED0AE060`).
* **Verification**:
  * `go test -v ./internal/gates -run "TestResolveSafeGhBinary|TestRunGhReviewCheckPreserves|TestValidateRepoSlug|TestAppendCopilotReviewForceAudit"`

### Unit 3 (`224.003-T`): CLI `gsd gate copilot-review` Operator-Authorization & Bypass-Audit Hardening (`F15933A0`, `ED0AE060`, `9C89DF42`)

* **Source Stash IDs**: `F15933A0` (`high` / `task`), `ED0AE060` (`high` / `task`), `9C89DF42` (`medium` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.25 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `224.002-T` (`blocks`)
* **Files / Target Files**:
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
* **Changes Required**:
  1. **`internal/cli/cli.go` (`runGateCopilotReview` & `GateUsage`)**:
     * Add `--operator-reason <reason>` (and alias `--reason <reason>`) to `runGateCopilotReview` and `GateUsage`, and capture `customGh := ""` when `--gh <path>` is passed (previously `--gh` advanced `i++` and silently discarded `args[i]`).
     * Validate `prNum, err := gates.ValidatePRNumberArg(prStr)` and `if err := gates.ValidateRepoSlug(repo); err != nil` before any gate check or early return; on error, write to `stderr` and return `2` (`F15933A0`).
     * Enforce explicit operator authorization (`ED0AE060`, `F15933A0`):
       * Whenever `force`, `enforcement == "disabled"`, or `customGh != ""` is used, validate `gates.ValidateOperatorReason(operatorReason)`. If `operatorReason` is missing or invalid, write a clear refusal message to `stderr` (`"gate copilot-review: --force, --enforcement disabled, and --gh require explicit operator authorization via --operator-reason <reason>"`) and return `2`.
     * Validate and bind custom `--gh` (`9C89DF42`, `F15933A0`):
       * When `customGh != ""`, call `resolvedGh, err := gates.ResolveSafeGhBinary(customGh, workspace)`. If `err != nil`, write to `stderr` and return `2`. Bind `ctx = gates.WithCustomGhBinary(ctx, resolvedGh)` before invoking `gateReviewCheckFunc`.
     * Audit `--enforcement disabled` (`F15933A0`):
       * Before returning `0` on `enforcement == "disabled"`, call `gates.AppendCopilotReviewForceAudit(workspace, map[string]any{"gate": "copilot-review", "override_kind": "enforcement_disabled", "pr_number": prNum, "repo": repo, "enforcement": enforcement, "force": force, "custom_gh": customGh, "operator_reason": operatorReason, "review_state": "DISABLED"})`. If the audit write fails, write error to `stderr` and return `1` (fail closed).
     * Audit `--gh` and `--force` (`F15933A0`, `ED0AE060`):
       * After `gateReviewCheckFunc` (and any `--max-wait` polling) completes, if `(force && !res.Passed) || customGh != ""`:
         * Record `origState := res.ReviewState` and `origPassed := res.Passed`.
         * Call `auditPath, auditErr := gates.AppendCopilotReviewForceAudit(workspace, map[string]any{"gate": "copilot-review", "override_kind": overrideKind, "pr_number": prNum, "repo": repo, "enforcement": enforcement, "force": force, "custom_gh": customGh, "operator_reason": operatorReason, "original_state": origState, "original_passed": origPassed})`.
         * If `auditErr != nil`, set `res.Passed = false`, `res.ReviewState = "AUDIT_FAILED"`, `res.Summary = fmt.Sprintf("PR #%d: copilot-review override audit failed closed: %v", prNum, auditErr)`, emit report, and return `1`.
         * When `force && !origPassed`, set `res.Passed = true` and append `fmt.Sprintf(" [OPERATOR FORCE OVERRIDE RECORDED: %s]", auditPath)` to `res.Summary`.
  2. **`internal/cli/cli_test.go`**:
     * Add `TestGateCopilotReviewRequiresOperatorReasonAndAuditsForceDisabledAndGh` testing:
       * `--force` without `--operator-reason` exits `2` and does not pass;
       * `--enforcement disabled` without `--operator-reason` exits `2`;
       * `--gh` without `--operator-reason` exits `2`, and `--gh ./gh` (relative or inside workspace) with `--operator-reason` exits `2`;
       * `--repo "o/r\ninjected"` or `7\ninjected` exits `2` (`F15933A0`);
       * `--force --operator-reason "operator approved emergency hotfix"` on a blocking result writes `.gsd/gates/copilot-review-force.jsonl` with a single JSON line and exits `0`;
       * `--enforcement disabled --operator-reason "repo does not use copilot"` writes `.gsd/gates/copilot-review-force.jsonl` and exits `0`;
       * Configuration matrix over `gateReviewCheckFunc`: `auto`, `required`, and `disabled` (with `--operator-reason`), plus review-lifecycle state transitions on the same `headRefOid` without a new push (`WAITING_FOR_REVIEW -> COMMENTED (PASS)` and `UNDISPOSITIONED_BODY_FINDINGS -> COMMENTED with verified disposition marker (PASS)` on re-evaluation);
       * Audit write failure (for example symlinked `.gsd/gates/copilot-review-force.jsonl`) fails closed with exit `1` (`AUDIT_FAILED`).
* **Verification**:
  * `go test -v ./internal/cli -run "TestGateCopilotReview"`

### Unit 4 (`224.004-T`): Review-Recorder `artifact_body_file` Read-Source Allow-List & Input Containment (`C1177E75`)

* **Source Stash IDs**: `C1177E75` (`medium` / `bug`)
* **Size / Complexity**: `M` / `medium` (~1.25 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files / Target Files**:
  * `internal/ops/reviewops.go`
  * `internal/ops/reviewrecord.go`
  * `internal/ops/reviewops_test.go`
  * `internal/ops/reviewrecord_test.go`
* **Changes Required**:
  1. **`internal/ops/reviewrecord.go` & `internal/ops/reviewops.go`**:
     * In `internal/ops/reviewrecord.go`, add `resolveAllowedDocsRoot(realRoot string) (string, error)` (or extend `resolveAllowedReviewDocRoots` to also return `docsRootPrefix string`, e.g., `"docs/"` or the validated `<docs.root>/` from `.gsd/config.yaml`).
     * Update `resolveBodyFile` in `internal/ops/reviewops.go` to `resolveBodyFile(root, bodyFile, planPath, manifestPath, artifactPath string) (string, error)`:
       1. Resolve `realRoot, err := resolveRoot(root)` and `abs, rel, err := containedRel(realRoot, root, bodyFile)`.
       2. Check `info, err := os.Lstat(abs)`: if `err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular())`, return `"", fmt.Errorf("%w: artifact_body_file must be a regular file", ErrPathEscape)`.
       3. **Extension allow-list**: Check `ext := strings.ToLower(path.Ext(rel))` and `base := path.Base(rel)`. Require `(ext == ".md" || ext == ".txt") && len(base) > len(ext)`; otherwise return `"", fmt.Errorf("%w: artifact_body_file %q must have a .md or .txt extension", ErrPathEscape, rel)`.
       4. **Directory allow-list**: Resolve `docsRootPrefix, err := resolveAllowedDocsRoot(realRoot)` (default `"docs/"`). Allow `rel` ONLY when either:
          * `strings.HasPrefix(rel, docsRootPrefix)` AND `rejectDotComponents(rel) == nil`, OR
          * `(strings.HasPrefix(rel, ".gsd/scratch/") || strings.HasPrefix(rel, ".gsd/review-scratch/"))` AND `rejectDotComponents(strings.TrimPrefix(rel, ".gsd/")) == nil`.
          Otherwise return `"", fmt.Errorf("%w: artifact_body_file %q must reside under %s or .gsd/scratch/", ErrPathEscape, rel, docsRootPrefix)`.
       5. **Target path collision refusal**: For each target path `tp` in `[]string{planPath, manifestPath, artifactPath}`:
          * If `strings.TrimSpace(tp) == ""` { continue }
          * Resolve `tpAbs, tpRel, tpErr := containedRel(realRoot, root, tp)`. If `tpErr == nil`:
            * If `rel == tpRel` or `strings.EqualFold(rel, tpRel)` or `sameFileAt(abs, tpAbs)` { return `"", fmt.Errorf("%w: artifact_body_file %q must not be the plan, manifest, or target artifact path", ErrPathEscape, rel)` }
       6. Return `abs, nil`.
     * Update `ReviewRecordResultSpec` in `internal/ops/reviewops.go` to pass `str("plan_path"), str("manifest_path"), str("artifact_path")` to `resolveBodyFile`.
  2. **`internal/ops/reviewops_test.go` & `internal/ops/reviewrecord_test.go`**:
     * Extend `TestReviewOperations_RefuseOutOfSurfacePaths` and add `TestReviewOperations_BodyFileReadSourceAllowList` covering:
       * Refused extensions: `docs/reviews/credentials.json`, `docs/reviews/prod.key`, `docs/reviews/script.sh`, `docs/reviews/noext` -> `PATH_REJECTED`;
       * Refused directories outside `<docs.root>/` and `.gsd/scratch/`: `secrets/prod.key`, `secrets/notes.md`, `README.md`, `internal/ops/notes.txt`, `.gsd/config.yaml`, `.gsd/notes.md` -> `PATH_REJECTED`;
       * Refused target collisions: `artifact_body_file` equal to `plan_path` (`docs/plans/demo-plan.md`), `manifest_path` (`docs/reviews/demo-plan-review.md`), or `artifact_path` (`docs/reviews/review-history/demo-plan-review-attempt-01.md`) -> `PATH_REJECTED`;
       * Allowed sources: `docs/reviews/body.md`, `docs/reviews/body.txt`, and `.gsd/scratch/review-body.md` -> `REVIEW_RECORDED`.
* **Verification**:
  * `go test -v ./internal/ops -run "TestReviewOperations|TestRecordReviewResult"`

### Unit 5 (`224.005-T`): GitHub PR Automation Template/Mirror Alignment (`2E6761C1`, `F5E3A976`, `1AD61D32`, `ED0AE060`, `3FC709F9`), P-018 Policy Update, CI `copilot-review` Check & Operator Guide (`BE43E5F1`), and Manifest Checksums

* **Source Stash IDs**: `2E6761C1` (`high` / `task`), `F5E3A976` (`medium` / `task`), `1AD61D32` (`medium` / `task`), `BE43E5F1` (`high` / `task`), `ED0AE060` (`high` / `task`), `3FC709F9` (`high` / `bug`)
* **Size / Complexity**: `M` / `low` (~1.25 hours)
* **Harness Surface**: `harness-surface:none`
* **Dependencies**: `224.001-T`, `224.003-T` (`blocks`)
* **Files / Target Files**:
  * `templates/instructions/github-pr-automation.instructions.md.tmpl`
  * `.github/instructions/github-pr-automation.instructions.md`
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `.github/workflows/ci.yml`
  * `docs/design-docs/ci-required-check-operator-guide.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/instructions/github-pr-automation.instructions.md.tmpl` & `.github/instructions/github-pr-automation.instructions.md`**:
     * **§1.1 Request Shadow Review (`1AD61D32`, `F5E3A976`)**:
       * Document the GraphQL `requestReviews` mutation (`botIds: ["BOT_kgDOCnlnWA"]`, `union: true`) via `gh api graphql` as the supported CLI fallback when `mcp_github_request_copilot_review` is unavailable:
         ```bash
         gh api graphql -f query='
           mutation RequestCopilotReview($prId: ID!, $botId: ID!) {
             requestReviews(input: { pullRequestId: $prId, botIds: [$botId], union: true }) {
               pullRequest { reviewRequests(first: 5) { nodes { requestedReviewer { __typename ... on Bot { login } } } } }
             }
           }
         ' -f prId="<pr_node_id>" -f botId="BOT_kgDOCnlnWA"
         ```
       * Keep the warning not to use `gh pr edit --add-reviewer` (which fails on `gh 2.81.0`).
     * **§1.2 Poll for Review Completion — Timeout (`2E6761C1`)**:
       * Replace the contradictory timeout paragraph with explicit two-branch wording aligned with §1.9.4 Check 5:
         * **When Copilot review is engaged (or `copilot_review.enforcement: required`)**: if no completed Copilot review for the current `headRefOid` arrives after 15 minutes (5 poll attempts, or `--max-wait`), `gsd gate copilot-review` returns `REVIEW_TIMEOUT`, which **BLOCKS** the merge under P-018 (`--admin` does not bypass). Halt and escalate to the operator rather than proceeding without the review.
         * **When Copilot review is NOT engaged (`enforcement: auto` and Copilot was neither requested nor reviewed)**: proceed without it, log a warning, and note in the PR description that optional shadow review was unavailable.
     * **§1.6.1 step 4 (`3FC709F9`, `F373C349`)**:
       * State that the gate honours a `Copilot-Review-Body-Disposition` marker only from a `User`-typed (`__typename == "User"`) repository `OWNER`, `MEMBER`, or `COLLABORATOR` whose effective repository permission is verified as `write`, `maintain`, or `admin` (failing closed as `VERIFY_FAILED` when permission cannot be verified).
     * **§1.9.1 Readiness Query (`F5E3A976`)**:
       * Add `pageInfo { hasPreviousPage startCursor }` to `reviews(last: 50)` and add `comments(last: 100) { nodes { databaseId body author { login __typename } authorAssociation } pageInfo { hasPreviousPage startCursor } }` to `pullRequest`.
     * **§1.9.4 Check 5 & §1.9.6 item 6 (`ED0AE060`, `F15933A0`)**:
       * In §1.9.4 Check 5, specify that any operator-authorized override requires `--force --operator-reason "<reason>"` (logged to `.gsd/gates/copilot-review-force.jsonl`).
       * In §1.9.6 item 6, remove `(or an audited --force override is recorded)` so the item reads: `The §1.9.4 Check 5 copilot-review gate returned a PASS verdict for the current headRefOid. A COPILOT_REVIEW_BLOCK is never satisfied by the activation record, and an agent under DARK_MODE_ACTIVE must never self-authorize --force without explicit in-session operator authorization (--operator-reason).`
     * **Reconcile all template/mirror drift (`F5E3A976`)**:
       * Align §1.1, §1.2, §1.3 heading, §1.4 step 3 (`gofmt -l cmd internal`, `markdownlint "**/*.md"`, `go test ./...` resolved from `{{FORMAT_CHECK_COMMAND}}`, `{{LINT_COMMAND}}`, `{{TEST_COMMAND}}`), §1.7 heading (`### 1.7 Push Fixes and Re-request Shadow Review`), §1.8, §1.9, §1.9.1, §1.9.2, §1.9.4 Check 1–5 (`**GATE FAILS.** Halt.`), §1.9.5, and §1.10 steps 1–5 between `templates/instructions/github-pr-automation.instructions.md.tmpl` and `.github/instructions/github-pr-automation.instructions.md` (with `{{REPO_OWNER}}` -> `softwaresalt` and `{{REPO_NAME}}` -> `GSD` in the mirror).
  2. **`templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`**:
     * Update P-018 **Statement**, **Review-body findings (threadless)**, **Bounded-timeout escape**, and **Relationship to P-017** (and append a corresponding Amendment Log entry) to reflect:
       * `Copilot-Review-Body-Disposition: <review id>` requires a `User`-typed author with `OWNER`, `MEMBER`, or `COLLABORATOR` affiliation AND verified `write`, `maintain`, or `admin` effective repository permission (fail-closed as `VERIFY_FAILED` when unverifiable);
       * `--force` requires explicit operator authorization via `--operator-reason <reason>` (logged to `.gsd/gates/copilot-review-force.jsonl`, updating the legacy `.gsd/gates/copilot-review-force-audit.log` reference in **Bounded-timeout escape**) and is never self-authorized by a `DARK_MODE_ACTIVE` activation record.
  3. **`.github/workflows/ci.yml` & `docs/design-docs/ci-required-check-operator-guide.md` (`BE43E5F1`)**:
     * In `.github/workflows/ci.yml`:
       * Add `workflow_dispatch` (with optional `pr_number` input) alongside `pull_request` so review-lifecycle transitions (`WAITING_FOR_REVIEW` -> completed review, or `UNDISPOSITIONED_BODY_FINDINGS` / `UNRESOLVED_THREADS` -> dispositioned/resolved on the same `headRefOid` without a new push) can be re-evaluated on the current PR head via workflow/job re-run or bounded `--max-wait`.
       * Add job `copilot-review` (`name: copilot-review (P-018)`, `if: github.event_name == 'pull_request' || (github.event_name == 'workflow_dispatch' && inputs.pr_number != '')`, `runs-on: ubuntu-latest`, `permissions: contents: read`, `pull-requests: read`, `continue-on-error: ${{ vars.COPILOT_REVIEW_GATE_REQUIRED != 'true' }}`):
         * Uses SHA-pinned `actions/checkout@df4cb1c069e1874edd31b4311f1884172cec0e10 # v6.0.3` (`persist-credentials: false`) and `actions/setup-go@0aaccfd150d50ccaeb58ebd88d36e91967a5f35b # v5.4.0`, builds `gsd`, and invokes `gsd gate copilot-review` on the PR number (`${{ github.event.pull_request.number || inputs.pr_number }}`) with `--repo "${{ github.repository }}"`, `--enforcement "${{ vars.COPILOT_REVIEW_GATE_ENFORCEMENT || 'auto' }}"`, `--max-wait "${{ vars.COPILOT_REVIEW_GATE_MAX_WAIT_SECONDS || '0' }}"`, and (when `vars.COPILOT_REVIEW_GATE_OPERATOR_REASON != ''`, required whenever `COPILOT_REVIEW_GATE_ENFORCEMENT == 'disabled'`) `--operator-reason "${{ vars.COPILOT_REVIEW_GATE_OPERATOR_REASON }}"` with `GH_TOKEN: ${{ github.token }}`.
       * Add `copilot-review` to `ci-gate`'s `needs: [changes, test, markdownlint, topology-check, copilot-review]` and include `${{ needs['copilot-review'].result }}` in `ci-gate`'s result check loop (where `"skipped"` on `push` events passes cleanly and `"failure"` when `COPILOT_REVIEW_GATE_REQUIRED == 'true'` fails `ci-gate`).
     * Update `docs/design-docs/ci-required-check-operator-guide.md` to document:
       * the `copilot-review` job and its inclusion in the `ci gate` aggregation check;
       * the supported `COPILOT_REVIEW_GATE_REQUIRED` (`true` | unset), `COPILOT_REVIEW_GATE_ENFORCEMENT` (`auto` | `required` | `disabled`, where `disabled` requires `COPILOT_REVIEW_GATE_OPERATOR_REASON`), and `COPILOT_REVIEW_GATE_MAX_WAIT_SECONDS` repository variables;
       * how review-lifecycle transitions on the same `headRefOid` (`WAITING_FOR_REVIEW` -> completed review, or `UNDISPOSITIONED_BODY_FINDINGS` / `UNRESOLVED_THREADS` -> disposition comment posted / thread resolved without a new push) are refreshed on the PR head SHA via `gh run rerun` on the PR's `ci.yml` check suite or `--max-wait`.
  4. **`.gsd/harness-manifest.yaml`**:
     * Recompute and update SHA-256 checksums for `.github/instructions/github-pr-automation.instructions.md` and `.github/policies/workflow-policies.md` so `gsd verify-workspace --workspace . --json` exits 0 with 0 blockers.
* **Verification**:
  * `gsd verify-workspace --workspace . --json`
  * `npx markdownlint-cli2 "templates/instructions/github-pr-automation.instructions.md.tmpl" ".github/instructions/github-pr-automation.instructions.md" "templates/policies/workflow-policies.md.tmpl" ".github/policies/workflow-policies.md" "docs/design-docs/ci-required-check-operator-guide.md"`

## Plan Hardening Analysis (P-006)

### 1. Blast Radius & Cross-Boundary Coupling
* **Gate & CLI Surface (`internal/gates/`, `internal/cli/`)**:
  * `trustedDispositionsWithMeta` and `ParseStructuredBodyFindingsWithAnchors` harden the P-018 review-body disposition and open-findings anchor checks without breaking existing callers (`ParseStructuredBodyFindings` remains a backward-compatible wrapper, and `EvaluateReviewPayload` enforces strict permission verification with zero implicit-write fallback while `issueComment` and `ghFake` test builders supply explicit verified permission metadata).
  * `ResolveSafeGhBinary` is confined to the default `RunGhSubprocessFunc` implementation (plus CLI `--gh` validation in `runGateCopilotReview`), preventing untrusted working-directory binary execution on Windows and POSIX while keeping hermetic unit tests that swap `RunGhSubprocessFunc` completely isolated from the host `PATH`.
  * Requiring `--operator-reason` on `--force`, `--enforcement disabled`, and `--gh` closes every unaudited bypass vector in `gsd gate copilot-review` (both locally and in CI via `COPILOT_REVIEW_GATE_OPERATOR_REASON`) while keeping standard `--enforcement auto` and `--enforcement required` invocations unchanged.
* **Review Operation Surface (`internal/ops/`)**:
  * Restricting `resolveBodyFile` to `.md`/`.txt` under `<docs.root>/` or `.gsd/scratch/` (and refusing `plan_path`, `manifest_path`, and `artifact_path`) closes the arbitrary-file exfiltration vector (`C1177E75`) without changing the `review_record-result` MCP/CLI parameter schema.
* **Template, Policy, CI, and Manifest Surfaces**:
  * `github-pr-automation.instructions.md(.tmpl)` and `workflow-policies.md(.tmpl)` stay in lockstep with the Go gate contract and `.gsd/harness-manifest.yaml` checksums.
  * The new `copilot-review` job in `.github/workflows/ci.yml` complies with `ci-security.instructions.md` (full-SHA pinned actions, `persist-credentials: false`, explicit job-level least-privilege `permissions`) and defaults to advisory (`continue-on-error: ${{ vars.COPILOT_REVIEW_GATE_REQUIRED != 'true' }}`) until the operator enables `COPILOT_REVIEW_GATE_REQUIRED=true` (matching `topology-check` so a mid-round PR push while Copilot is still reviewing does not fail `ci-gate` unless required).

### 2. Invariants Preserved
* **Effective-Permission Trust Invariant (`3FC709F9`, `F373C349`)**: A `Copilot-Review-Body-Disposition` marker never clears `UNDISPOSITIONED_BODY_FINDINGS` unless its author is a `User` (`__typename == "User"`), has `OWNER`, `MEMBER`, or `COLLABORATOR` affiliation, AND has verified `write`, `maintain`, or `admin` repository permission; unverifiable permission on an undispositioned review fails closed (`VERIFY_FAILED`).
* **Real Thread-Comment Anchor Binding Invariant (`F373C349`, `5383C4C3`)**: In an `N open findings` span, only distinct finding items carrying a `#discussion_r<id>` anchor that matches a real Copilot-authored inline review thread comment `databaseId` on the same PR reduce the unanchored count `U = max(0, N_open - A_valid)`.
* **No Unaudited Gate Bypass Invariant (`F15933A0`, `ED0AE060`, `9C89DF42`)**: `--force`, `--enforcement disabled`, and `--gh` all require `--operator-reason <reason>`, reject control characters in `--repo`/`<pr>`, resolve `gh` outside `cwd`/`workspace`, and durably append a single-line JSONL record to `.gsd/gates/copilot-review-force.jsonl` (failing closed on audit write error).
* **Recorder Read-Source Containment Invariant (`C1177E75`)**: `review_record-result` never reads `artifact_body_file` from outside `<docs.root>/` or `.gsd/scratch/`, never reads non-`.md`/`.txt` files, and never reads `plan_path`, `manifest_path`, or `artifact_path`.

### 3. Rollback & Recovery Plan
* All changes are modularized into 5 self-contained units (`224.001-T`..`224.005-T`) with zero schema migrations. Each unit can be reverted independently via `git revert <commit>` or the entire shipment via `git revert -m 1 <merge_sha>`.

## Plan Review

* **Manifest**: `docs/reviews/2026-10-30-copilot-review-gate-and-recorder-hardening-plan-review.md`
* **Attempt 1 Artifact**: `docs/reviews/review-history/2026-10-30-copilot-review-gate-and-recorder-hardening-plan-review-attempt-01.md`
* `dispatch_mode: multi-agent`
* `decision: PASS`
* **Persona Verdicts**:
  * Architecture Strategist (`gpt-6.1-sol` anchor route): `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)
  * Security Lens Reviewer: `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)
  * Scope Boundary Auditor: `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)
  * Constitution Reviewer: `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)

