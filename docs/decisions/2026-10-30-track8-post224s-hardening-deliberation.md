---
title: "Deliberation: Track 8 Post-224-S Hardening — Review Lock Leaf & Durability, Hold-Scan & DAG Readiness Fail-Closed Semantics, Recorder Write-Surface Allow-List & Rollback Ordering, Bounded-Read/Containment Edge Cases, Agent Tool-Grant Enforcement, and Policy/Docs Alignment"
description: "Stage deliberation (P-021 C5/C6) for deferred-scope-expansion stash entries 03D7E481, A0FBAC76, C084040D, AA7B7BB0, 33C5D598 (folded with 9C62388C), FD7DA424, A39F430D, AED6CCCD, 543A568A (folded with 4D600C75), and 9C58AB4D into Feature 218-F / Shipment 225-S"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "03D7E481"
  - "A0FBAC76"
  - "C084040D"
  - "AA7B7BB0"
  - "33C5D598"
  - "9C62388C"
  - "FD7DA424"
  - "A39F430D"
  - "AED6CCCD"
  - "543A568A"
  - "4D600C75"
  - "9C58AB4D"
requires_plan_hardening: "yes"
---

# Deliberation: Track 8 Post-224-S Hardening — Review Lock Leaf & Durability, Hold-Scan & DAG Readiness Fail-Closed Semantics, Recorder Write-Surface Allow-List & Rollback Ordering, Bounded-Read/Containment Edge Cases, Agent Tool-Grant Enforcement, and Policy/Docs Alignment

## 1. Problem Frame

Following the merge and post-merge closure of Track 8 follow-up shipment `224-S` (`217-F`, PR #52, merge commit `f753ad750b673f2fd0cd8a17c98387bd0fa51feb`), ten P-021 C2 `DEFERRED SCOPE EXPANSION` stash entries from `224-S` — plus two earlier complementary/overlapping `DEFERRED SCOPE EXPANSION` entries (`9C62388C` from `186-S` / `180-F`, PR #39, and `4D600C75` from `192-S` / `186-F`) identified during the P-021 C5 unconditional duplicate scan — require Stage deliberation (`P-021 C6`) and decomposition into Feature `218-F` / Shipment `225-S`:

1. **`03D7E481` (`high`, `bug`, deferred from `224-S` / `217.003-T`, PR #52)**: Harden the per-manifest review lock leaf (`internal/ops/reviewrecord.go` `acquireManifestLock`, `reviewlock_unix.go`, `reviewlock_windows.go`) against three residual classes outside `217.003-T`:
   - **(a) Hard-linked lock leaf**: A hard link planted at `.<manifest>.review.lock` pointing to a regular file (even outside the workspace on the same filesystem) passes `Lstat`, `O_NOFOLLOW` / `FILE_FLAG_OPEN_REPARSE_POINT`, and `os.SameFile`, and is then truncated and overwritten with lock owner metadata and unlinked on release. We must inspect link count on the opened descriptor/handle (`Stat_t.Nlink > 1` on Unix, `ByHandleFileInformation.NumberOfLinks > 1` on Windows) and refuse multiply-linked lock leaves with `ErrPathEscape` before truncating, writing, or unlinking.
   - **(b) Windows `ERROR_ACCESS_DENIED` on delete-pending / close-then-remove contention**: On Windows, a contender racing a prior holder's `f.Close()` + `os.Remove(lockAbs)` can receive `ERROR_ACCESS_DENIED` (`syscall.Errno(5)`) during the brief delete-pending window instead of `ERROR_SHARING_VIOLATION` (`syscall.Errno(32)`), surfacing `RECORDING_FAILED` instead of `RECORDING_ACTIVE`. After re-verifying `rejectUnsafeLockLeaf(lockAbs)` (so directories/reparse points still fail with `ErrPathEscape`), retry within a bounded window (`lockOpenAttempts = 8`) and map persistent contention on an existing regular lock leaf to `ErrRecordingActive`.
   - **(c) Case-folded lock and alias-aware intent-marker identity**: On case-insensitive filesystems (Windows, default macOS), `A.md` and `a.md` derive distinct `.A.md.review.lock` / `.a.md.review.lock` and `.A.md.review-pending.json` / `.a.md.review-pending.json` filenames unless handled carefully; however, unconditionally lower-casing `.review-pending.json` and accepting `strings.EqualFold(in.Manifest, mRel)` would merge distinct manifests (`Demo-Plan-Review.md` and `demo-plan-review.md`) on case-sensitive filesystems (where recovery for `demo-plan-review.md` after a crash on `Demo-Plan-Review.md` would inspect the wrong roster and delete `Demo-Plan-Review.md`'s referenced artifact). We must keep `manifestLockRel` lower-cased for lock contention while keeping `pendingIntentRel` case-preserving and accepting a case-variant `.review-pending.json` only when `os.SameFile` proves the two manifest paths (or their case-toggled pending-marker probe in the same directory) are filesystem aliases on a case-insensitive filesystem.
2. **`A0FBAC76` (`medium`, `bug`, deferred from `224-S` / `217.004-T`, PR #52)**: Make newly created directories durable in `internal/ops/reviewrecord.go`. Currently `acquireManifestLock`, `createExclusive`, and `recordReviewResult` (`recordStepArtifact`) call `os.MkdirAll(..., 0o755)` without syncing each newly created directory's parent directory, so a power failure can lose the directory entry while retaining the updated plan reference.
3. **`C084040D` (`high`, `bug`, deferred from `224-S` / `217.002-T`, PR #52)**: Close remaining fail-open paths in `internal/gates/holds.go` and `internal/cli/cli.go`:
   - **(a) Duplicate `id` across `queue/*.md`**: `loadHoldItems` overwrites `items[it.id]` without checking for duplicates, allowing a later file to shadow a held item.
   - **(b) Non-bool/non-string `custom_fields.hold` / `on_hold` and scalar/malformed `labels`**: `customFieldHeld` ignores maps, lists, or integers (e.g. `hold: {reason: "x"}` or `hold: 1`), and `normalizeStringList(fm["labels"])` ignores scalar `labels: on-hold` or malformed non-string label shapes.
   - **(c) Error-swallowing `LoadShipmentCoverage`**: Mark `LoadShipmentCoverage` deprecated in favor of `LoadShipmentCoverageChecked` and migrate test call sites.
   - **(d) Unchecked `LoadDAGFromDirectory` error in `runGateDAGReadiness`**: `internal/cli/cli.go` (~L1049) discards the error from `gates.LoadDAGFromDirectory(dirs[0])`, allowing a corrupt queue item to report `status: "ok"` from partial DAG data.
4. **`AA7B7BB0` (`high`, `bug`, deferred from `224-S` / `217.003-T` & `217.005-T`, PR #52)**: Restrict the write and read surface of `review_record-result` and `review_recover-recording` (`internal/ops/reviewops.go`, `internal/ops/reviewrecord.go`) so `plan_path` must resolve under the workspace's configured plans root (`docs.root`/`docs.subdirectories.plans` from `.gsd/config.yaml`, defaulting to `docs/plans/`, `*.md`), `manifest_path` and `artifact_path` must resolve under the workspace's configured reviews root (`docs.root`/`docs.subdirectories.reviews`, defaulting to `<docs.root>/reviews/`, `*.md`), no path component in `plan_path`, `manifest_path`, `artifact_path`, `artifact_body_file`, or configured doc-root segments may begin with `.`, and non-conforming paths are refused with `ErrPathEscape` (`PATH_REJECTED`).
5. **`33C5D598` (`medium`, `bug`, deferred from `224-S` / `217.004-T`, PR #52) + folded `9C62388C` (`medium`, `bug`, deferred from `186-S` / `180.007-T`, PR #39)**: Harden review-recorder rollback, recovery, and frontmatter edge cases in `internal/ops/reviewrecord.go`:
   - **(a) Stop rollback chain at the first hard error (`33C5D598` a + `9C62388C` a)**: If plan or manifest restoration fails with a hard (non-`ErrAtomicWriteParentSync`) error during `rollback`, stop the rollback chain immediately and retain `.review-pending.json` instead of continuing to unlink `p.artifactAbs`, so the manifest on disk never references a deleted artifact and `RecoverReviewRecording` can roll forward deterministically.
   - **(b) `RecoverReviewRecording` roll-back `os.ReadFile(artifactAbs)` error handling (`33C5D598` b)**: Treat only `errors.Is(err, fs.ErrNotExist)` as an absent artifact; on any other read error (permission, directory, I/O), return an error and retain `.review-pending.json`.
   - **(c) Unify success-path intent removal (`33C5D598` c)**: Use `removeIntent(p.intentAbs)` (which syncs the parent directory) on the happy path at the end of `recordReviewResult` instead of bare `os.Remove`.
   - **(d) Plan frontmatter `revision` presence and body line-ending preservation (`9C62388C` b-c)**: Require `revision` (or `plan_revision`) in `checkPlanRevision` (failing with `ErrReviewResultInvalid` when missing instead of silently passing), detect frontmatter EOL from the opening fence in `splitPlan`/`updatePlanReviewReference` without rewriting mixed line endings in the plan body, and document/test Family-A `yaml.Marshal` behavior.
6. **`FD7DA424` (`medium`, `task`, deferred from `224-S` / `217.005-T`, PR #52)**: Add structural enforcement tests in `internal/checkpoint/activation_test.go` pinning the Orchestrator agent's `{{BACKLOG_TOOLS_GUARDED}}` / enumerated `checkpoint.BacklogitTools` frontmatter declaration (no `backlogit/*` wildcard, no `backlogit_create_checkpoint`) and Stage's `gsd/review_record-result` and `gsd/review_recover-recording` MCP tool grants (backed by `.mcp.json`).
7. **`A39F430D` (`medium`, `task`, deferred from `224-S` / `217.001-T` & `217.004-T`, PR #52)**: Bounded-read and containment edge cases across `internal/harnessread`, `internal/ops`, and `internal/bundle`:
   - **(a)** Saturate `int64(bound)+1` in `readHomeZip` and `bound++` in `readOpenFile` (`internal/harnessread/reader.go`) at `math.MaxInt64` / `math.MaxInt` so `MaxFileBytes: math.MaxInt` never overflows.
   - **(b)** Fix `untrustedSuffix` (`internal/ops/containment.go`) when an absolute candidate uses a symlink, 8.3 short name, or case-variant spelling for an ancestor above the workspace root (resolve ancestor prefixes with `EvalSymlinks` to find the prefix matching `realRoot` and judge only the suffix below `realRoot`).
   - **(c)** Make `DiscoverReviewVerdictConsumers` (`internal/ops/reviewconsumers.go`) accumulate per-path errors across all tracked surface-root files rather than aborting on the first offending path.
   - **(d)** Document the deliberate cross-platform contract that `rejectUnsafeNames` enforces reserved-name, trailing-dot/space, and `:` rules on all OSes for workspace-relative paths.
   - **(e)** Harden `BuildZip` (`internal/bundle/bundle.go`) to refuse symlinks/non-regular files under `BundledRoots` (`os.Lstat` + `d.Type()` check) and bound per-file reads with `DefaultMaxBundleFileBytes`.
   - **(f)** Return `ErrPathEscape` (without `ErrExecShellForbidden`) from `rejectDotDotAfterLink` (`internal/ops/exec.go`) when `ExecSpec.Dir` contains `..` after a symlink.
8. **`AED6CCCD` (`low`, `task`, deferred from `224-S` / `217.003-T` & `217.004-T`, PR #52)**: Maintainability and test-robustness cleanups in `internal/ops`:
   - Extract shared `stampLockOwner`, `removeFileDurable`, and `resolveRoot` helpers in `internal/ops/reviewrecord.go`; deduplicate `reviewops.go` workspace/dispatch-mode helpers; move `recordSteps` to `reviewrecord_test.go` and simplify SHA-256 string comparison; add `absOf`/`intentAbsFor`/`attemptFor` helpers in `reviewrecord_test.go`; and add `ExecFixedArgv` tests in `internal/ops/exec_test.go` for mid-run context cancellation/deadline and flood-then-hang behavior.
9. **`543A568A` (`low`, `task`, deferred from `224-S` / `217.001-T`..`217.005-T`, PR #52) + folded `4D600C75` (`low`, `task`, deferred from `192-S` / `186.001-T` & `186.002-T`)**: Clarify P-004 RED-evidence handling for Go roster tests, production-stub marker attribution, per-task evidence fields in the P-004 Postcondition, and P-002/P-004 treatment of `harness-surface:none` code-route tasks in `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, `templates/skills/harness-architect/SKILL.md.tmpl`, and `.github/skills/harness-architect/SKILL.md`.
10. **`9C58AB4D` (`low`, `task`, deferred from `224-S` / `217.003-T` & `217.005-T`, PR #52)**: Update `templates/skills/plan-review/SKILL.md.tmpl` and `.github/skills/plan-review/SKILL.md` to document `RECORDING_ACTIVE` refusal and retry/handling guidance; update `.github/skills/install-harness/SKILL.md` (~L278) and `internal/verifyworkspace/verify.go` (~L858) to note that `{{BACKLOG_TOOLS_GUARDED}}` applies to Stage, Ship, and the Orchestrator; add the `224-S` entry to `CHANGELOG.md`; append a supersession note in `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` `source_history` explaining that the shipped Windows lock omits `FILE_FLAG_DELETE_ON_CLOSE`; resolve the literal `{{DEFAULT_BRANCH}}` at `.github/agents/_ship.agent.md` (~L1043) to `main`; and refresh `.gsd/harness-manifest.yaml` checksums for all modified manifest-tracked artifacts.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Comment ID |
|---|---|---|---|---|---|---|
| `03D7E481` | `bug` / `high` | `217.003-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `PRRT_kwDOVWDC_s6xwwJJ` (`PRRC_kwDOVWDC_s8AAAABB1b5Tw`, reconciled from `N/A`; also local SEC-1, R-4, CR-01) |
| `A0FBAC76` | `bug` / `medium` | `217.004-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`) | `PRRT_kwDOVWDC_s6xwwJh` (`PRRC_kwDOVWDC_s8AAAABB1b5ew`) |
| `C084040D` | `bug` / `high` | `217.002-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review SEC-2, SEC-3, CR-008, CR-009) |
| `AA7B7BB0` | `bug` / `high` | `217.005-T`, `217.003-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review SEC-4) |
| `33C5D598` | `bug` / `medium` | `217.004-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review R-1, R-2, CR-001, M-08; reconciled with `9C62388C`) |
| `9C62388C` | `bug` / `medium` | `180.007-T` | `180-F` | `186-S` | `#39` (`6249f46551c088069c7a6ffb5e116c79ad120e0d`, reconciled from `N/A`) | `N/A` (local pre-PR review; folded with `33C5D598`) |
| `FD7DA424` | `task` / `medium` | `217.005-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review FIND-02, SEC-5) |
| `A39F430D` | `task` / `medium` | `217.001-T`, `217.004-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review R-5, R-6, SEC-6, CR-005) |
| `AED6CCCD` | `task` / `low` | `217.003-T`, `217.004-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review M-05..M-16, CR-05, CR-011) |
| `543A568A` | `task` / `low` | `217.001-T`..`217.005-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review CR-002, CR-010; reconciled with `4D600C75`) |
| `4D600C75` | `task` / `low` | `186.001-T`, `186.002-T` | `186-F` | `192-S` | `N/A` (pre-PR local review on `192-S`; no late PR identifier found) | `N/A` (local pre-PR review M11, L7, F9; folded with `543A568A`) |
| `9C58AB4D` | `task` / `low` | `217.005-T`, `217.003-T` | `217-F` | `224-S` | `#52` (`f753ad750b673f2fd0cd8a17c98387bd0fa51feb`, reconciled from `N/A`) | `N/A` (local pre-PR review CR-003, FIND-01, FIND-03, FIND-04, F-3) |

### 2.2 Unconditional Duplicate Scan Outcomes (P-021 C5 Obligation A)

An unconditional full-corpus scan across `.backlogit/stash.jsonl` produced the following recorded outcomes across all four P-021 C5 disposition categories:

* **`03D7E481` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found.
* **`A0FBAC76` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found.
* **`C084040D` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found (`F7ECBA29` in archive is the shipped `217.002-T` scope).
* **`AA7B7BB0` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found.
* **`33C5D598` & `9C62388C` (`DUPLICATE / COMPLEMENTARY MERGE`)**: `33C5D598` carried `DISCOVERY-STATUS: AMBIGUOUS 9C62388C`. Inspection confirmed that `9C62388C` (captured `2026-10-28T15:06:11Z` from `180.007-T` / `180-F` / `186-S`) and `33C5D598` (captured `2026-10-29T21:17:59Z` from `217.004-T` / `217-F` / `224-S`) overlap directly on item (a) (rollback/recovery divergence when plan or manifest restore fails during `RecordReviewResult` rollback) and carry complementary `internal/ops/reviewrecord.go` edge cases on items (b)-(c). Both entries were updated in place via `backlogit_stash_edit` to cross-reference each other and unify their scope into Unit 2 (`218.002-T`), and both will be archived via `backlogit_stash_archive` at Step 5.6.
* **`FD7DA424` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found (`0CAF7F21` targets unmarked raw-create producers, a separate surface).
* **`A39F430D` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found.
* **`AED6CCCD` (`CLEAN DUPLICATE SCAN`)**: No duplicate active stash entry found.
* **`543A568A` & `4D600C75` (`DUPLICATE / COMPLEMENTARY MERGE`)**: `543A568A` carried `DISCOVERY-STATUS: AMBIGUOUS 4D600C75`. Inspection confirmed that `4D600C75` (captured `2026-10-05T07:13:15Z` from `186.001-T` & `186.002-T` / `186-F` / `192-S`) and `543A568A` (captured `2026-10-29T21:18:00Z` from `217.001-T`..`217.005-T` / `217-F` / `224-S`) both target the P-004 RED-evidence contract and marker-attribution rules in `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md`. Both entries were updated in place via `backlogit_stash_edit` and folded into Unit 6 (`218.006-T`), and both will be archived via `backlogit_stash_archive` at Step 5.6.
* **`9C58AB4D` (`CLEAN DUPLICATE SCAN`)**: Clean for items (a)-(d); item (e) resolves the single literal `{{DEFAULT_BRANCH}}` placeholder on `.github/agents/_ship.agent.md` L1043 while leaving full Ship mirror re-rendering to active stash `FD85BC61`.

### 2.3 Late-Identifier Reconciliation Outcomes (P-021 C5 Obligation B)

* **`03D7E481`**: Recovered **`PR #52`** (merge commit `f753ad750b673f2fd0cd8a17c98387bd0fa51feb`) and hosted Copilot round-1 review thread **`PRRT_kwDOVWDC_s6xwwJJ`** (comment `PRRC_kwDOVWDC_s8AAAABB1b5Tw` on `internal/ops/reviewlock_unix.go:70`) from `docs/closure/224-S-217-F-post-merge-closure.md` and `gsd gate copilot-review 52 --repo softwaresalt/GSD --json`. Updated in place via `backlogit_stash_edit`.
* **`C084040D`, `AA7B7BB0`, `33C5D598`, `FD7DA424`, `A39F430D`, `AED6CCCD`, `543A568A`, `9C58AB4D`**: Recovered **`PR #52`** (merge commit `f753ad750b673f2fd0cd8a17c98387bd0fa51feb`) from `docs/closure/224-S-217-F-post-merge-closure.md`; `review-thread: N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local review finding"). Updated in place via `backlogit_stash_edit`.
* **`9C62388C`**: Recovered **`PR #39`** (merge commit `6249f46551c088069c7a6ffb5e116c79ad120e0d`) from `docs/closure/186-S-180-F-post-merge-closure.md`; `review-thread: N/A` stands as a truthful terminal record. Updated in place via `backlogit_stash_edit`.
* **`4D600C75`**: No late PR or review-thread identifier found for `192-S` (`no late identifier found`); cross-referenced with `543A568A` (`PR #52`). Updated in place via `backlogit_stash_edit`.

## 3. Prior Learnings Consulted (Step 1.8)

Retrieved high-confidence institutional learnings from `docs/compound/`:

1. **`docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md`**:
   - A hard link planted at `.<manifest>.review.lock` passes `Lstat`, `O_NOFOLLOW`, and `os.SameFile`; reject link count > 1 on the opened handle/descriptor before truncating or writing metadata.
   - Directory durability is a chain: after syncing intent parent and rollback directories, newly created directories (`os.MkdirAll`) must also have their parent directories synced so their directory entries survive power loss.
   - Cross-compile the `internal/ops` Linux test binary (`GOOS=linux go test -c ./internal/ops`) and run it under WSL to exercise the Unix `flock` and `Stat_t.Nlink` code paths from a Windows host.
2. **`docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` & `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`**:
   - Bounded readers must saturate `limit + 1` lookahead at `math.MaxInt64` / `math.MaxInt` so near-max bounds never overflow to negative values.
   - On Windows or symlinked parent paths, an absolute candidate path inside the workspace may spell ancestors above the workspace root via a symlink, 8.3 short name, or case variant; `untrustedSuffix` must resolve ancestor prefixes to `realRoot` so ancestors outside the workspace root are never judged by `rejectUnsafeNames`.
3. **`docs/compound/2026-10-28-review-authority-admission-pitfalls.md` & `docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md`**:
   - Never swallow non-`ErrNotExist` read errors when classifying or recovering artifacts.
   - Structural tests for tool declarations must enumerate and pin all pipeline agents (`_stage`, `_ship`, `_orchestrator`) and `.mcp.json` allowlists.
4. **`docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md`**:
   - Every roster test must reach a production RED-phase stub through its own specified behavior, and characterization/structural tests that reach no stub must be recorded outside the roster.

## 4. Design Decisions & Options Considered

### Decision D1: Per-Manifest Lock Leaf Hard-Link Refusal, Windows Delete-Pending Contention, and Case-Folded Lock / Alias-Aware Intent Identity (`03D7E481` + `AED6CCCD` a)

* **Options Considered**:
  - *Option A*: Stop writing owner metadata into `.review.lock` altogether so hard-linked files are not truncated/written, while still unlinking `.review.lock` on release.
  - *Option B*: Unconditionally lower-case both `manifestLockRel` and `pendingIntentRel` and accept `strings.EqualFold(in.Manifest, mRel)` in `RecoverReviewRecording`. Rejected because on a case-sensitive filesystem, `Demo-Plan-Review.md` and `demo-plan-review.md` are distinct manifest files; if recording `Demo-Plan-Review.md` crashes after persisting its roster, running recovery for `demo-plan-review.md` would match `.demo-plan-review.md.review-pending.json` via `EqualFold`, inspect `demo-plan-review.md` (absent or missing the attempt), and roll back by deleting `Demo-Plan-Review.md`'s referenced artifact!
  - *Option C (Chosen)*: Keep diagnostic owner metadata (`stampLockOwner`) AND explicitly inspect link count on the opened descriptor/handle (`Stat_t.Nlink > 1` on Unix for both `fdStat` and `pathStat`; `ByHandleFileInformation.NumberOfLinks > 1` on Windows) before any truncation, metadata write, or unlink on release — refusing `nlink > 1` with `ErrPathEscape` (`PATH_REJECTED`). Combine this with bounded retry/mapping of Windows `ERROR_ACCESS_DENIED` on regular lock leaves to `ErrRecordingActive`, lower-casing `manifestLockRel` (`"." + strings.ToLower(path.Base(manifestRel)) + ".review.lock"`) so concurrent writers contend on a single lock name even before the manifest exists on case-insensitive filesystems, and keeping `pendingIntentRel` case-preserving (`"." + path.Base(manifestRel) + ".review-pending.json"`) with an alias-aware lookup (`findPendingIntentForManifest` / `manifestPathsAlias` using `os.SameFile`) in `prepareRecording` and `RecoverReviewRecording`.
* **Rationale**: Inspecting `Nlink > 1` / `NumberOfLinks > 1` on the opened file handle and refusing before any mutation or unlink closes both the overwrite and unlink vectors while retaining diagnostic PID/timestamp metadata. Lower-casing `manifestLockRel` serializes case-variant callers under one lock, while keeping `pendingIntentRel` case-preserving and accepting a case-variant `.review-pending.json` only when `os.SameFile` proves filesystem aliasing preserves distinct manifest identities on case-sensitive filesystems (`Demo-Plan-Review.md` vs `demo-plan-review.md`) and still unifies true case-insensitive aliases on Windows/macOS.

### Decision D2: Config-Aware Review-Recorder Write-Surface Allow-List, Durable Ancestor Directory Creation, and Rollback/Recovery Hard-Error Ordering (`AA7B7BB0`, `A0FBAC76`, `33C5D598`, `9C62388C`, `AED6CCCD` b-e)

* **Chosen Direction**:
  1. **Config-Aware Write-Surface Allow-List (`AA7B7BB0`)**: Add `resolveAllowedReviewDocRoots(realRoot string) (plansPrefix, reviewsPrefix string, err error)` and `validateReviewSurfacePath(realRoot, slashRel, role string) error` in `internal/ops/reviewrecord.go` (wrapping `ErrPathEscape` so `reviewErrorResult` returns `PATH_REJECTED`):
     - Derive allowed documentation roots from the workspace's trusted `.gsd/config.yaml` (matching `internal/verifyworkspace/verify.go:644–661`): read `docs.root` (default `"docs"`), `docs.subdirectories.plans` (default `"plans"`), and `docs.subdirectories.reviews` (default `"reviews"`), falling back to `"docs/plans/"` and `"docs/reviews/"` when `.gsd/config.yaml` is absent. Validate that configured `docs.root` and subdirectory values are clean, non-empty relative slash paths with no `".."` or dot-prefixed segments (`!strings.HasPrefix(comp, ".")`), failing closed with `ErrPathEscape` if `.gsd/config.yaml` is a symlink/escape, malformed YAML, or configures an unsafe/dot-prefixed root.
     - Every component of `slashRel` must be non-empty and must not start with `.` (`!strings.HasPrefix(comp, ".")`), preventing writes or reads inside `.git/`, `.github/`, `.gsd/`, `.vscode/`, or hidden files.
     - `plan_path` (`role == "plan"`) must start with `plansPrefix` (e.g. `"docs/plans/"` by default, or `"knowledge/design/"` when `.gsd/config.yaml` sets `docs.root: "knowledge"` and `docs.subdirectories.plans: "design"`) and end with `".md"` (case-insensitive, with a non-empty stem before `.md`).
     - `manifest_path` (`role == "manifest"`) and `artifact_path` (`role == "artifact"`) must start with `reviewsPrefix` (e.g. `"docs/reviews/"` by default, or `"knowledge/reviews/"` under the custom layout above) and end with `".md"` (case-insensitive, with a non-empty stem before `.md`).
     - In `acquireManifestLock` and `RecoverReviewRecording`, validate `mRel` with `validateReviewSurfacePath(realRoot, mRel, "manifest")` before creating any directory or lock file.
     - In `ReviewRecordResultSpec` (`internal/ops/reviewops.go`), also reject `artifact_body_file` if its workspace-relative resolved path (`filepath.ToSlash(rel)`) has any dot-prefixed component (`strings.HasPrefix(comp, ".")`), returning `PATH_REJECTED`.
  2. **Durable Creation of Missing Ancestor Directories (`A0FBAC76`)**: Add `mkdirAllDurable(realRoot, dirAbs string) error` in `internal/ops/reviewrecord.go`:
     - Walk from `realRoot` down to `dirAbs` component by component. For each directory component that does not yet exist, create it with `os.Mkdir(cur, 0o755)` (if `os.IsExist(err)`, treat as existing) and immediately call `syncDirDurable(filepath.Dir(cur))` on its parent directory before descending.
     - Use `mkdirAllDurable` in `acquireManifestLock`, `createExclusive`, and `recordReviewResult` (`recordStepArtifact`).
  3. **Stop Rollback Chain on First Hard Error & Harden Recovery (`33C5D598` + `9C62388C`)**:
     - In `rollback`: execute the reverse-order steps (`wrote.plan`, `wrote.manifest`, `wrote.artifact`). If any step returns a hard error (`err != nil && !errors.Is(err, ErrAtomicWriteParentSync)`), append `err` to `rerrs` and stop the rollback chain immediately without unlinking `p.manifestAbs` or `p.artifactAbs`. If a step returns only `ErrAtomicWriteParentSync`, append `err` to `rerrs` (so `.review-pending.json` is retained) and continue rolling back earlier steps.
     - In `RecoverReviewRecording` (roll-back branch): inspect `art, err := os.ReadFile(artifactAbs)`; if `err != nil && !errors.Is(err, fs.ErrNotExist)`, return `"", fmt.Errorf("recover: read orphan artifact: %w", err)` and retain `.review-pending.json`.
     - In `recordReviewResult` (after `recordStepFinish`): replace bare `os.Remove(p.intentAbs)` with `removeIntent(p.intentAbs)` so intent removal is durably synced on the commit path as well.
     - In `checkPlanRevision`: require `revision` (or `plan_revision`) to be present in plan frontmatter; if neither key exists, return `fmt.Errorf("%w: plan frontmatter is missing revision", ErrReviewResultInvalid)`.
     - In `splitPlan` / `updatePlanReviewReference`: detect frontmatter EOL (`\r\n` vs `\n`) from the frontmatter block only (opening `---\r\n` vs `---\n`) and format only the frontmatter lines with `eol`, concatenating `rest` (the plan body from the closing `---` onward) verbatim without replacing `\n` across the body.
     - Refactor repeated helpers (`resolveRoot`, `removeFileDurable`, `reviewops.go` workspace/dispatch helpers, and `reviewrecord_test.go` path/hook helpers per `AED6CCCD` b-e).

### Decision D3: Fail-Closed Hold-Scan Duplicate-ID & Value-Shape Checks, `LoadShipmentCoverage` Deprecation, and `runGateDAGReadiness` Error Check (`C084040D`)

* **Chosen Direction**:
  1. In `loadHoldItems` (`internal/gates/holds.go`):
     - If `items[it.id]` already exists, return `nil, fmt.Errorf("queue entry %s: duplicate id %q in frontmatter", e.Name(), it.id)`.
     - Validate `fm["labels"]`: accept `nil`, `[]any`, `[]string`, or a scalar `string` (treating a non-empty scalar string `labels: "on-hold"` as `[]string{s}`, or an empty string as `nil`); if `fm["labels"]` is any other type (map, int, bool) or a slice containing non-string elements, return a fail-closed error `queue entry %s: malformed labels in frontmatter`.
     - Validate `fm["custom_fields"]`: if `fm["custom_fields"] != nil` and is not `map[string]any`, return a fail-closed error `queue entry %s: malformed custom_fields in frontmatter`.
  2. In `customFieldHeld(v any)` (`internal/gates/holds.go`):
     - Return `false, ""` when `v == nil`.
     - For `bool`: return `t, "true"` when `t` is true, else `false, ""`.
     - For `string`: return `false, ""` when trimmed lower-case is `""`, `"false"`, or `"none"`, else `true, s`.
     - For any other non-nil value (such as `map[string]any`, `[]any`, `int`, `float64`): return `true, fmt.Sprint(v)` so structured or numeric hold markers fail closed as held.
  3. Mark `LoadShipmentCoverage` with `// Deprecated: use LoadShipmentCoverageChecked, which returns errors instead of an empty map.` and migrate test callers in `internal/gates/holds_test.go` to `LoadShipmentCoverageChecked`.
  4. In `runGateDAGReadiness` (`internal/cli/cli.go` ~L1049): check `nodes, dagErr := gates.LoadDAGFromDirectory(dirs[0])`; if `dagErr != nil`, return the degraded payload (`status: "degraded"`, `degraded_reason: dagErr.Error()`, `authorizes_claim: false`, `next_eligible: nil`, `next_eligible_reason: "degraded"`) instead of continuing with partial `nodes`.

### Decision D4: Bounded-Read Saturation, `untrustedSuffix` Ancestor Resolution, Consumer Inventory Resilience, `BuildZip` Symlink Refusal, and Exec Error/Timeout Hardening (`A39F430D` + `AED6CCCD` f)

* **Chosen Direction**:
  1. In `internal/harnessread/reader.go`: saturate the +1 lookahead in both `readHomeZip` (`limit := int64(math.MaxInt64); if int64(bound) < math.MaxInt64 { limit = int64(bound) + 1 }`) and `readOpenFile` (`if bound < math.MaxInt { bound++ }`).
  2. In `internal/ops/containment.go` (`untrustedSuffix`): when `filepath.IsAbs(candidate)` does not match `absRoot` or `realRoot` by textual prefix, walk `candidate`'s ancestor prefixes and resolve each existing prefix with `filepath.EvalSymlinks`; as soon as a prefix resolves to `realRoot` (or `strings.EqualFold` on Windows when `sameFile` holds), return only the candidate suffix below that prefix so ancestor directories above the workspace root (e.g. `/tmp/aux/workspace/file.txt` or 8.3 short paths) are never judged by `rejectUnsafeNames`. Document that `rejectUnsafeNames` intentionally applies across all OSes on workspace-relative components for cross-platform repository portability (`A39F430D` d).
  3. In `internal/ops/reviewconsumers.go` (`DiscoverReviewVerdictConsumers`): accumulate errors across all tracked surface-root files (`var errs []error`) and return `errors.Join(errs...)` at the end of the loop if any surface-root file failed containment or bounded read, so a single offending path never hides other offending paths in the inventory.
  4. In `internal/bundle/bundle.go` (`BuildZip`): inspect `os.Lstat(full)` on each root entry and `d.Type()` inside `filepath.WalkDir`, returning an explicit error if any entry under `BundledRoots` is a symlink (`os.ModeSymlink != 0`) or irregular file, and read each bundled regular file via a bounded helper capped at `DefaultMaxBundleFileBytes`.
  5. In `internal/ops/exec.go` (`rejectDotDotAfterLink`): return `fmt.Errorf("%w: ambiguous working directory %q (\"..\" after a symlink)", ErrPathEscape, dir)` wrapping `ErrPathEscape` only (not `ErrExecShellForbidden`), and update `TestExecFixedArgv_RejectsDotDotInDirAfterSymlink` + add mid-run context cancellation/deadline and flood-then-hang tests in `internal/ops/exec_test.go` (`AED6CCCD` f). Also update the `verify.go` comment at ~L858 (`9C58AB4D` b) in this Go unit so Unit 6 stays 100% free of `.go` files.

### Decision D5: Structural Enforcement Tests for Agent Tool Grants (`FD7DA424`)

* **Chosen Direction**:
  - In `internal/checkpoint/activation_test.go`, add `TestOrchestratorToolDeclarationsAreGuarded` and `TestStageDeclaresReviewOperationMCPTools` pinning:
    1. `templates/agents/_orchestrator.agent.md.tmpl` uses `{{BACKLOG_TOOLS_GUARDED}}` and never `{{BACKLOG_TOOLS}}`, `backlogit/*`, or `backlogit_create_checkpoint`.
    2. `.github/agents/_orchestrator.agent.md` contains no `backlogit/*` wildcard and no `backlogit_create_checkpoint`, and its `backlogit/*` entries match `checkpoint.BacklogitTools`.
    3. `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` declare both `gsd/review_record-result` and `gsd/review_recover-recording`, both of which are present in `.mcp.json` `mcpServers.gsd.tools`.
    4. `.github/agents/_orchestrator.agent.md` is included in `TestManifestReportsNoDriftForActivatedSurfaces`.

### Decision D6: Policy/Skill/Docs/Manifest Alignment (`543A568A`, `4D600C75`, `9C58AB4D`)

* **Chosen Direction**:
  - Keep Unit 6 (`218.006-T`) strictly free of `.go` files (`harness-surface:none`):
    1. Update `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` (P-002, P-004, and Amendment Log `1.42.0`) plus `templates/skills/harness-architect/SKILL.md.tmpl` and `.github/skills/harness-architect/SKILL.md` to:
       - Define the accepted Go RED convention alongside Python `NotImplementedError` (`panic("<prefix>:<t>")` in a production RED-phase stub, or per-test `-run '^TestName$'` assertion failure against an inert production stub mapped to `<prefix>:<t>` in the per-task RED evidence record).
       - Require every roster test's marker/failure to originate from a production RED-phase stub (a test body raising/panicking its own marker directly is refused), and state the required per-task RED evidence record fields in the P-004 Postcondition (`4D600C75`).
       - Explicitly state the P-002/P-004 treatment of `harness-surface:none` code-route tasks (tasks touching only templates, mirrors, registries, or manifests with no production source module under `src/`, `cmd/`, `internal/`, or `{{SOURCE_DIR}}` carry `harness-surface:none` and receive `harness-ready` from `harness-architect` after compilation/structural checks without a RED roster, whereas `harness-verification-gated` is exclusively for docs-only tasks under `docs/`).
    2. Update `templates/skills/plan-review/SKILL.md.tmpl` and `.github/skills/plan-review/SKILL.md` to list `RECORDING_ACTIVE` among the typed refusal codes and document that `RECORDING_ACTIVE` means another recorder or recovery process currently holds the per-manifest lock (wait/retry rather than running `recover-recording`).
    3. Update `.github/skills/install-harness/SKILL.md` (~L278) to state that `{{BACKLOG_TOOLS_GUARDED}}` is the agent tool declaration for Stage, Ship, and the Orchestrator.
    4. Add a `224-S` / `217-F` summary bullet under `## Unreleased -> ### Changed` in `CHANGELOG.md`.
    5. Append a supersession note to `source_history` in `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` noting that the shipped Windows lock (`217.003-T`) omits `FILE_FLAG_DELETE_ON_CLOSE` so a planted target is never deleted on close.
    6. Replace the literal `{{DEFAULT_BRANCH}}` on `.github/agents/_ship.agent.md` line 1043 with `main`.
    7. Refresh `.gsd/harness-manifest.yaml` checksums for all modified tracked artifacts (`.github/policies/workflow-policies.md`, `.github/skills/harness-architect/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/skills/install-harness/SKILL.md`, `.github/agents/_ship.agent.md`).

## 5. Decomposition & Sequencing Summary

| Task ID | Title | Stash IDs | Surface | Size / Complexity | Depends On |
|---|---|---|---|---|---|
| `218.001-T` | Harden per-manifest review lock leaf (hard-link `nlink > 1` refusal, Windows `ERROR_ACCESS_DENIED` contention retry/mapping, case-folded lock & alias-aware pending-intent identity, and `stampLockOwner` helper) | `03D7E481`, `AED6CCCD` (a) | `harness-surface:harness-architect` | `M` / `medium` | — |
| `218.002-T` | Restrict review-recorder write surface to configured plans/reviews doc roots, durably sync newly created ancestor directories, stop rollback at first hard error, and harden recovery/frontmatter helpers | `AA7B7BB0`, `A0FBAC76`, `33C5D598`, `9C62388C`, `AED6CCCD` (b-e) | `harness-surface:harness-architect` | `M` / `medium` | `218.001-T` |
| `218.003-T` | Fail closed on duplicate queue IDs, non-bool/non-string hold values, and scalar/malformed labels in `internal/gates/holds.go`, deprecate `LoadShipmentCoverage`, and check `LoadDAGFromDirectory` error in `runGateDAGReadiness` | `C084040D` | `harness-surface:harness-architect` | `M` / `medium` | — |
| `218.004-T` | Harden bounded-read `MaxFileBytes` saturation, `untrustedSuffix` symlink/short-name ancestor resolution, `DiscoverReviewVerdictConsumers` error aggregation, `BuildZip` symlink refusal, and `ExecFixedArgv` `Dir` error/timeout tests | `A39F430D`, `AED6CCCD` (f-g), `9C58AB4D` (`verify.go` comment) | `harness-surface:harness-architect` | `M` / `medium` | — |
| `218.005-T` | Add structural enforcement tests in `internal/checkpoint/activation_test.go` pinning Orchestrator guarded backlogit tools and Stage review MCP tool grants | `FD7DA424` | `harness-surface:none` | `S` / `low` | — |
| `218.006-T` | Clarify P-004 Go RED convention & stub attribution, P-002 `harness-surface:none` code-route semantics, `plan-review` `RECORDING_ACTIVE` guidance, `install-harness` docs, `224-S` plan/CHANGELOG notes, and manifest checksums | `543A568A`, `4D600C75`, `9C58AB4D` | `harness-surface:none` | `M` / `low` | `218.005-T` |
