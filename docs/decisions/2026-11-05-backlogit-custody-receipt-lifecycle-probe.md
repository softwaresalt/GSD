---
title: "Spike Probe: Backlogit 1.13.0 (5d47e8d) Custody Receipt Staging Lifecycle, Digest Domain Separation, and Self-Reference Boundaries"
source: docs/decisions/2026-11-05-backlogit-custody-receipt-lifecycle-probe.md
doc_type: decision
description: "Empirical CLI probe in an isolated workspace-contained synthetic fixture verifying backlogit 1.13.0 (5d47e8d) custody preview/offer/accept/verify behavior across unstaged-then-staged (Case A), staged-first (Case B), post-offer byte/index drift, and receipt-owning shipment manifest self-reference (Case C) for 235-S (228-F, 1D48B514)."
docline:
  type: spike
  date: 2026-11-05
  time_box: "1h"
  conclusion: proceed
  confidence: high
  linked_parent_work_item: "228-F"
  promoted_to: ["plan"]
  tags: [custody, workflow-custody, staging-order, digest-domains, pre-claim, windows]
observed_revision: "46bf4157b1001090efa6cd9b4f09e6d2eff35fb4"
observed_at: "2026-11-05T02:23:30Z"
stash_entries:
  - "1D48B514"
---

# Spike Probe: `backlogit 1.13.0` (`5d47e8d`) Custody Receipt Staging Lifecycle, Digest Domain Separation, and Self-Reference Boundaries (`235-S` / `228-F`)

## 1. Scope & Objective

During pre-publication verification of `docs/plans/2026-11-04-backlogit-workflow-custody-handoff-plan.md` (Revision 6), a receipt-staging ordering contradiction was identified:

* If `backlogit custody preview` and `backlogit custody offer` are invoked while a newly created Stage planning artifact (`docs/plans/*.md`) is **unstaged** (`staged_state: "unstaged_only"`), `preview` emits `index_sha256: ""` in `resolved_entries`.
* When Orchestrator Step 1.5 (or Ship carry-forward) Step B subsequently stages that file via `git --literal-pathspecs add -A -- <carry_forward_paths...>`, `.git/index` acquires a non-empty `index_sha256`, which violates both `backlogit`'s receipt digest check and GSD's Step C `indexFileDigest(workspace, entry.Path) == entry.IndexSHA256` condition.

To establish a verified, non-contradictory provider protocol against pinned local `.\.bin\backlogit.exe` (`version 1.13.0`, commit `5d47e8d`, build `2026-11-03T18:02:00Z`, `SHA256: 46974EA86852EA50C5E106B41DC7C773B27FBAC4BA9B96D7A4F233084C386B27`) without touching live `.backlogit` state or `.gsd/worktree-baseline.json`, Stage executed a bounded empirical CLI investigation in the workspace-contained ignored scratch fixture `.proof-scratch/custody-receipt-probe-20261105a`.

> **Evidence Truth & Scope Boundary Clarification (`2026-11-05`–`2026-11-06`)**:
> This empirical probe (`observed_at: 2026-11-05T02:23:30Z`, plus parent positive dry-run replay at `2026-11-05T03:06:38Z`, parent CLI flag-parser syntax checks `custody accept --dry-run=true --help` / `--dry-run=false --help` at `2026-11-05T05:17:43Z` and `custody offer --dry-run=true --help` / `--dry-run=false --help` at `2026-11-06T02:30:47Z` [which confirm Boolean `--dry-run=<true|false>` argv grammar only], and the supplemental synthetic isolated-index `write-tree` / `git commit` probe at `2026-11-05T20:11:52Z` in Section 4 below) verified **only** the `backlogit 1.13.0` (`5d47e8d`) **provider** operations (`custody preview`, `custody offer`, idempotent `git add` re-staging no-op, and read-only `custody accept --by ship --dry-run` / `custody verify`) in `.proof-scratch/custody-receipt-probe-20261105a` and standard **Git plumbing / `GIT_INDEX_FILE` `cache-tree` behavior** (`git read-tree`, `git update-index --index-info`, `git diff-index --cached -z`, `git ls-files --stage -z`, `git write-tree`, and `GIT_INDEX_FILE=<idx> git commit -F <msg>`) in `.proof-scratch/c6-commit-probe-20261105`. **No live `custody accept` (`--dry-run=false`) was executed, no root-repository commit or hook was run, and NO proposed GSD flags or helpers (`--advisory`, `--verify-publication-digest`, `--require-staged-match`, `--verify-prepared-publication-index`, `StageCustodyPaths`, `VerifyStagePublicationSnapshot`, `TransitionWorktreeBaselineForShipment`, or GSD Steps S0 / A / C / D1..D3) were implemented or executed during these probes.** These empirical findings support the **proposed** GSD integration in `docs/plans/2026-11-04-backlogit-workflow-custody-handoff-plan.md` (Revision 17), whose GSD gate implementation and executable acceptance tests (`AC1`–`AC6`) remain planned for `235-S` execution.

## 2. Isolated Fixture Containment & Pre/Post Live Guard Evidence

* **Fixture Root**: `C:\Source\GitHub\GSD\.proof-scratch\custody-receipt-probe-20261105a` (canonical regular directory inside CWD; isolated Git repo initialized with `git init -b main`, base commit `93d23ac7c12db487970a860a86ac81646d9c9d8a`, checked-out non-default branch `chore/stage-001-S`).
* **Backlogit Root Isolation**: Every command invoked `C:\Source\GitHub\GSD\.bin\backlogit.exe --cwd C:\Source\GitHub\GSD\.proof-scratch\custody-receipt-probe-20261105a --no-update-check` with `BACKLOGIT_WORKSPACE_DIR=.backlog` and `TMP`/`TEMP` inside the fixture (`storage_root=C:\Source\GitHub\GSD\.proof-scratch\custody-receipt-probe-20261105a\.backlog`).
* **Sanitized Evidence File**: `C:\Source\GitHub\GSD\.proof-scratch\custody-receipt-probe-20261105a\probe-results.json`.
* **Live GSD Workspace Guard Invariance (Before vs. After All Fixture Probes, Prior to Legitimate Stage Planning Updates)**:
  * `.gsd/worktree-baseline.json` SHA-256: `4EA50EBA1EB3E14FC29939C6BB33AF3BACF3CE4B0E4900345732698D2B3944B6` (before) == `4EA50EBA1EB3E14FC29939C6BB33AF3BACF3CE4B0E4900345732698D2B3944B6` (after).
  * `.backlogit/queue/235-S.md` SHA-256: `4D09B0B0539A6339C83916A743647A09FC9DEA0D1789E57D868DFE92C2F52D98` (before) == `4D09B0B0539A6339C83916A743647A09FC9DEA0D1789E57D868DFE92C2F52D98` (after).
  * Real `.git/index` protected entries: `.gitmodules` `100644 edcf226d03a1252c2749bef634cc36b056ec4589 0` and `references/reality-check` `160000 72e43adf64c3c3232d771864597e335eee3f39d4 0` unchanged.

## 3. Concrete Cases & Observed Provider JSON Verdicts

### 3.1 Case A (`001-S`, `rcpt-case-a-1`): `preview` / `offer` on Unstaged Added Plan (`unstaged_only`) Followed by Staging — **UNSUPPORTED ORDERING**

1. **Preview while unstaged (`staged_state: "unstaged_only"`)**:
   * Command: `backlogit custody preview 001-S --candidates '[{"path":"docs/plans/2026-11-05-synthetic-probe-plan.md","change_kind":"added","staged_state":"unstaged_only","contributor":"stage","source_kind":"stage_artifact"}]' --json`
   * Exit Code: `0`
   * Output: `candidate_set_digest: "003478a024c034c8fb0118a37e4eae018f1eaca95cb0e3c95ef925758d3e4403"`, `required_authority_profile: "agent_workflow_handoff"`, `resolved_entries[0]`: `base_blob_sha256: ""`, `index_sha256: ""`, `worktree_sha256: "03f2ec58bb370175d6066a90c1098945c0df8c73c825c218ef5bc6b76a50ba00"`, `patch_digest_sha256: "45688e1b681dca75eee4a8e90afbe9cccf6b802e79dbe561f1e8af204a0d76fa"`.
2. **Offer while unstaged**:
   * Command: `backlogit custody offer 001-S --spec <rcpt-case-a-1-json> --json`
   * Exit Code: `0` (`status: "offered"`, `custody_revision: 0`; note that `active_receipt_id` is omitted/empty in `.backlog/queue/001-S.md` until a receipt is accepted).
   * While the file remains unstaged, `backlogit custody accept 001-S --receipt-id rcpt-case-a-1 --by ship --dry-run --json` exits `0` (`status: "accepted"`, `custody_revision: 1`, `dry_run: true`).
3. **Stage only `docs/plans/2026-11-05-synthetic-probe-plan.md` (`git add -- docs/plans/2026-11-05-synthetic-probe-plan.md`), then evaluate `accept --dry-run` and `verify`**:
   * `backlogit custody accept 001-S --receipt-id rcpt-case-a-1 --by ship --dry-run --json`:
     * Exit Code: **`1`**
     * Error: `Error: custody_stale_digest: custody accept: custody: stale digest: docs/plans/2026-11-05-synthetic-probe-plan.md` (because live `.git/index` now has `index_sha256 == "03f2ec58..." != ""`).
   * `backlogit custody verify 001-S --json`:
     * Exit Code: `0`, Semantic Verdict: `{"path":"docs/plans/2026-11-05-synthetic-probe-plan.md","receipt_id":"rcpt-case-a-1","verdict":"UNCOVERED","reason":"offered receipt is not accepted"}`.
   * **Additional Revision-Lock Observation**: While `rcpt-case-a-1` (`revision: 1`, `status: "offered"`) remains unaccepted (`envelope.custody_revision == 0`), calling `custody offer` again with `revision: 2` fails (`revision must be 1`), and calling `custody offer` with `revision: 1` fails (`custody_stale_revision: revision 1 is not greater than receipt rcpt-case-a-1 at revision 1`). Thus an unaccepted offer cannot be superseded in place before acceptance.

### 3.2 Case B (`002-S`, `rcpt-case-b-1`): Authorized Stage-Doc Staging First -> `preview` (`staged_matches_worktree`) -> `offer` -> No-Op Re-Stage -> Read-Only Verification — **SUPPORTED PROTOCOL**

1. **Authorized Stage-Doc Staging First**:
   * Command: `git -C <fixture> add -- docs/plans/2026-11-05-synthetic-probe-plan.md`
2. **Preview with `staged_state: "staged_matches_worktree"`**:
   * Command: `backlogit custody preview 002-S --candidates '[{"path":"docs/plans/2026-11-05-synthetic-probe-plan.md","change_kind":"added","staged_state":"staged_matches_worktree","contributor":"stage","source_kind":"stage_artifact"}]' --json`
   * Exit Code: `0`
   * Output:
     * `candidate_set_digest`: `"408ccacd2d3bc5658343464ba87a400b2f3c4c9a994a008d38bdf74034f06107"`
     * `required_authority_profile`: `"agent_workflow_handoff"`
     * `resolved_entries[0]`: `staged_state: "staged_matches_worktree"`, `base_blob_sha256: ""`, `index_sha256: "03f2ec58bb370175d6066a90c1098945c0df8c73c825c218ef5bc6b76a50ba00"`, `worktree_sha256: "03f2ec58bb370175d6066a90c1098945c0df8c73c825c218ef5bc6b76a50ba00"`, `patch_digest_sha256: "9983b329a16ce668e94f7277abb137d28817d2058426ae00d6b5e05215cfc7b4"`.
3. **Offer Staged Receipt (`rcpt-case-b-1`, `revision: 1`)**:
   * Command: `backlogit custody offer 002-S --spec <rcpt-case-b-1-json> --json`
   * Exit Code: `0` (`status: "offered"`, `custody_revision: 0`).
4. **No-Op Re-Staging (Publication Step B `git add -- docs/plans/2026-11-05-synthetic-probe-plan.md`) & Read-Only Acceptance Verification**:
   * Re-running `git add -- docs/plans/2026-11-05-synthetic-probe-plan.md` is a no-op on `.git/index`.
   * Read-only Positive Replay Command:
     `C:\Source\GitHub\GSD\.bin\backlogit.exe --cwd C:\Source\GitHub\GSD\.proof-scratch\custody-receipt-probe-20261105a --no-update-check custody accept 002-S --receipt-id rcpt-case-b-1 --by ship --dry-run --json`
   * Exit Code: **`0`**
   * Output: `{"shipment_id":"002-S","receipt_id":"rcpt-case-b-1","status":"accepted","authority_profile":"agent_workflow_handoff","custody_revision":1,"dry_run":true,"verdicts":[],"warnings":[]}` (independently replayed by parent at `2026-11-05T03:06:38Z` with exit `0`, `status: "accepted"`, `dry_run: true`, `custody_revision: 1`, leaving fixture `.backlog/queue/002-S.md` and live workspace state unchanged; parent also verified CLI parser syntax `custody accept --dry-run=true --help` and `custody accept --dry-run=false --help` at `2026-11-05T05:17:43Z`, both exit `0` without invoking acceptance).
   * Note on `custody verify` vs. `custody accept --dry-run`: While `rcpt-case-b-1` is in `status: "offered"` (prior to live Ship acceptance), `backlogit custody verify 002-S --json` exits `0` with semantic verdict `{"verdict":"UNCOVERED","reason":"offered receipt is not accepted"}`; `custody verify` emits `HANDOFF_AGENT_VERIFIED` only after Ship executes live `custody accept --by ship --dry-run=false`.
   * Note on Historical Fixture Expiry: `rcpt-case-b-1` in `.proof-scratch/custody-receipt-probe-20261105a` carried a bounded 2-hour `expires_at_utc` window (`2026-11-05T04:23:30Z`), so subsequent wall-clock expiry of that historical scratch fixture after `04:23:30Z` is expected and does not alter the recorded `2026-11-05T02:23:30Z` / `2026-11-05T03:06:38Z` observations.

### 3.3 Case C (`002-S` & `003-S`): Negative Byte/Index Tampering & Receipt-Owning Shipment Manifest Self-Reference — **REFUSED FAIL-CLOSED**

1. **Case C1 (Unstaged Worktree Byte Drift After Offer on `002-S`)**:
   * Appending an unstaged line to `docs/plans/2026-11-05-synthetic-probe-plan.md` causes `custody accept 002-S --receipt-id rcpt-case-b-1 --by ship --dry-run --json` to fail with **exit `1`**: `Error: custody_stale_digest: custody accept: custody: stale digest: docs/plans/2026-11-05-synthetic-probe-plan.md`.
2. **Case C2 (Staged Index + Worktree Byte Drift After Offer on `002-S`)**:
   * Staging the modified file via `git add` causes `custody accept 002-S --receipt-id rcpt-case-b-1 --by ship --dry-run --json` to fail with **exit `1`**: `Error: custody_stale_digest: custody accept: custody: stale digest: docs/plans/2026-11-05-synthetic-probe-plan.md`.
   * Restoring the original bytes and re-staging restores exit `0` on the positive replay command.
3. **Case C3 (`003-S`, `rcpt-case-c3-1` — Self-Reference of Receipt-Owning Shipment Manifest `.backlog/queue/003-S.md`)**:
   * Including `.backlog/queue/003-S.md` in `custody preview 003-S --candidates` and then running `custody offer 003-S --spec <rcpt-case-c3-1>` mutates `.backlog/queue/003-S.md` on disk (inserting `custom_fields.workflow_custody`). Immediately running `custody accept 003-S --receipt-id rcpt-case-c3-1 --by ship --dry-run --json` fails with **exit `1`**:
     `Error: custody_stale_digest: custody accept: custody: stale digest: .backlog/queue/003-S.md`.
   * **Proven Domain Separation Rule**: A `workflow-custody/v1` (`stage_to_ship_handoff`) receipt on `<shipment_id>` covers **only** Stage-owned documentation artifacts (`docs/{decisions,plans,exec-plans,reviews,memory}/**/*.md`) and **never** includes `<backlog_dir>/queue/<shipment_id>.md` in its own `entries`. GSD's Step A `gsd-publication-snapshot/v1` `candidate_set_digest` is a distinct digest domain computed *after* `custody offer` over the full `carry_forward_paths` (including `<backlog_dir>/queue/<shipment_id>.md`) and is never written back into `<backlog_dir>/queue/<shipment_id>.md`.

## 4. Supplemental `C6` Isolated-Index Physical Metadata vs. Semantic Staged-Entry Probe (`.proof-scratch/c6-commit-probe-20261105`)

During pre-publication verification of Revision 12 (`.proof-scratch/pub-r12-20261105/review-handoff.json`), Ship observed in a partial scratch probe (`.proof-scratch/pub-r12-20261105/fingerprint-probe.index`, which ran `git write-tree` only and did **not** run `git commit` or capture full pre/post stage listings) that `GIT_INDEX_FILE=<idx> git write-tree` changed the raw isolated index file from `size: 167564`, `sha256: ad03f4142ce8db54d453a203489198dc13a4ea7379674c766a301d4762a9960c` to `size: 167627`, `sha256: 10bd769f0985aad69d57d1f436b260e615ae1bf95231f2b672117db668ba3dfe` (`write_tree_oid: 6fec649942f7098a02bd9acf33cef9d9ed4fdd28`).

To verify actual `git commit` behavior across the full `--index-info` candidate sequence (`add`, `modify`, and `0 0000...` `delete` tombstone) without touching the parent repository, Stage executed a bounded synthetic Git fixture probe at `2026-11-05T20:11:52Z` in `C:\Source\GitHub\GSD\.proof-scratch\c6-commit-probe-20261105` (`probe-results.json`, base commit `H0 = 1d0ec96a9001557f8dde0ec3a711962cb012a918`, committed `H1 = c846f6a2cb13155b3197c63b66bff9df35637e73`, committed tree `1777ee5b4cf305631e99e6476d253568ddc3af55`):

1. **Case 1 (Cold Isolated Index: Step D1 `read-tree` + `update-index --index-info` -> Step D2 Read-Only `diff-index --cached -z` + `ls-files --stage -z` -> Step D3 `GIT_INDEX_FILE=<idx> git commit -F <msg>`)**:
   * **Post-D1 (`read-tree H0` + `update-index --index-info`, native exit `0`)**:
     - Raw physical index: `size = 278`, `mtime_ns = 1793938310127057500`, `raw_sha256 = f9240c1922013e7c2154ea33d15067560a5b36d11801ce0639df64cbd9dd2ad8`.
     - Semantic stage-0 listing (`git --no-optional-locks ls-files --stage` SHA-256): `9bb5c56c594012dd58169efe3f5bf09d356d8c94bee58bfa094de8c1a5370c66`.
     - Semantic delta (`git --no-optional-locks diff-index --cached --no-renames H0 --` SHA-256): `92780cfd0572e4d605072f03180e84e97591d04b15630d7ceed3438ad8ad283a`.
   * **Post-D2 (Read-Only `--no-optional-locks` `diff-index --cached -z` + `ls-files --stage -z`)**:
     - Raw physical index is **100% unchanged** (`size = 278`, `mtime_ns = 1793938310127057500`, `raw_sha256 = f9240c1922013e7c2154ea33d15067560a5b36d11801ce0639df64cbd9dd2ad8`), and semantic SHA-256s are **100% unchanged**.
   * **Post-D3 (After `GIT_INDEX_FILE=<idx> git commit -F <msg>`, native exit `0`, with an unverified post-D2 worktree edit present on disk)**:
     - **Physical Raw File Rewrite Confirmed**: `git commit` internally updates the index's `TREE` (`cache-tree`) extension when building the commit tree, changing `size` from `278` to **`375` bytes**, `mtime_ns` to `1793938311085957000`, and `raw_sha256` from `f9240c19...` to **`4530af04f4007bb3f56430337046fe40e13a38510acc788e2af166156148cf62`**.
     - **Semantic Staged Content & Commit Tree 100% Invariant**: Both `semantic_ls_files_stage_sha256` (`9bb5c56c594012dd58169efe3f5bf09d356d8c94bee58bfa094de8c1a5370c66`) and `semantic_diff_index_cached_sha256` (`92780cfd0572e4d605072f03180e84e97591d04b15630d7ceed3438ad8ad283a`) remain **byte-for-byte identical** to Post-D1 and Post-D2; `git diff-index --cached --no-renames H1 --` is empty; `git diff-tree -r --no-commit-id --raw --no-renames H0 H1 --` matches the pre-commit `diff-index --cached` output byte-for-byte; and the unverified post-D2 worktree edit did not enter `H1`.
2. **Case 2 (Cache-Tree Warm Index: `read-tree` + `update-index --index-info` -> `git write-tree` -> `git commit -F <msg>`, native exits `0`)**:
   * `git write-tree` returned `1777ee5b4cf305631e99e6476d253568ddc3af55` (matching `H1^{tree}`) and rewrote the raw index from `size: 278`, `raw_sha256: f9240c19...` to `size: 375`, `raw_sha256: 72d70a82ef8c38ddda91d3a39944f69030cfae8584cb17982c8d00f44943eeb4`; subsequent `git commit -F <msg>` on that warm index rewrote `raw_sha256` again to `4530af04f4007bb3f56430337046fe40e13a38510acc788e2af166156148cf62`, while `semantic_ls_files_stage_sha256` (`9bb5c56c...`) and `semantic_diff_index_cached_sha256` (`92780cfd...`) remained **100% invariant** across all three stages.
3. **Resulting `C6` Contract Rule (Plan Revision 17 — Incorporating `C6-R1` & `C6-R2`)**:
   * Separate **`ownedIndexSemanticSHA256` (`details.publication_index_semantic_sha256`, authoritative logical staged-entry + delta digest over `(expectedHeadSHA, ls-files --stage -z, diff-index --cached --no-renames -z <expectedHeadSHA> --)`, invariant across D1, D2, `write-tree`, and D3 `git commit`)** from **`ownedIndexRawFingerprint` (`details.publication_index_raw_sha256` + `size`/`mtime_ns`, physical diagnostic file fingerprint enforced from D1 through D2 to the pre-commit entry of D3)**. The sole active normative isolated-index pipeline is `Step D1 (git read-tree + git update-index --index-info) -> Step D2 (read-only verification) -> Step D3 (GIT_INDEX_FILE=<preparedIndexRel> git commit -F <msg>) -> verified post-commit refresh -> C6-R1 final pre-unlink equality check -> os.Remove` (no standalone pre-commit `git write-tree` cleanup shortcut is used or supported, `C6-R2`). After Step D3's owned `git commit` exits, `ownedIndexRawFingerprint` is refreshed **once** to `latestVerifiedRefreshedRawFingerprint` **only** after `<preparedIndexRel>.lock` absence, `liveSemanticSHA256 == ownedIndexSemanticSHA256`, `diff-index --cached -z HEAD` empty, `HEAD~1 == publication_parent_head_sha`, `diff-tree` parity, and `foreign_snapshot_digest` invariance all pass, **and immediately before invoking `os.Remove(<preparedIndexRel>)` (`C6-R1`), current on-disk `(size, mtime_ns, raw_sha256)` is re-read and required to equal `latestVerifiedRefreshedRawFingerprint` (retaining `<preparedIndexRel>` and `<runDirRel>` without another refresh on mismatch)**.

