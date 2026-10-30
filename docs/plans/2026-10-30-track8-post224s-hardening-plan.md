---
title: "Track 8 Post-224-S Hardening: Per-Manifest Review Lock & Durability, Hold-Scan & DAG Readiness Fail-Closed Semantics, Recorder Write-Surface Allow-List & Rollback Ordering, Bounded-Read/Containment Edge Cases, Agent Tool-Grant Enforcement, and Policy/Docs Alignment Plan"
description: "Deliver post-224-S hardening across internal/ops, internal/gates, internal/cli, internal/harnessread, internal/bundle, internal/checkpoint, internal/verifyworkspace, and policy/skill templates and mirrors (03D7E481, A0FBAC76, C084040D, AA7B7BB0, 33C5D598, 9C62388C, FD7DA424, A39F430D, AED6CCCD, 543A568A, 4D600C75, 9C58AB4D)"
doc_type: plan
date: 2026-10-30
plan_id: "track8-post224s-hardening"
artifact_version: 1
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "218-F"
shipment_id: "225-S"
deliberation_path: "docs/decisions/2026-10-30-track8-post224s-hardening-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-track8-post224s-hardening-deliberation.md covering stash entries 03D7E481, A0FBAC76, C084040D, AA7B7BB0, 33C5D598 (folded with 9C62388C), FD7DA424, A39F430D, AED6CCCD, 543A568A (folded with 4D600C75), and 9C58AB4D"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-30-track8-post224s-hardening-plan-review-attempt-01.md"
  - "updated to revision 2 to remediate PR #54 Copilot review threads PRRT_kwDOVWDC_s6x1OHb (alias-aware pending-marker identity preserving distinct manifests on case-sensitive filesystems) and PRRT_kwDOVWDC_s6x1OIT (deriving allowed plans/reviews doc roots from trusted .gsd/config.yaml)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/review-history/2026-10-30-track8-post224s-hardening-plan-review-attempt-02.md"
review_manifest: docs/reviews/2026-10-30-track8-post224s-hardening-plan-review.md
---

# Implementation Plan: Track 8 Post-224-S Hardening (`225-S` / `218-F`)

## Problem Frame

Twelve P-021 C2 `DEFERRED SCOPE EXPANSION` stash entries (`03D7E481`, `A0FBAC76`, `C084040D`, `AA7B7BB0`, `33C5D598` folded with `9C62388C`, `FD7DA424`, `A39F430D`, `AED6CCCD`, `543A568A` folded with `4D600C75`, and `9C58AB4D`) were deliberated in `docs/decisions/2026-10-30-track8-post224s-hardening-deliberation.md`:

1. **`03D7E481` (`high`, `bug`, PR #52 `PRRT_kwDOVWDC_s6xwwJJ`)**: Harden the per-manifest review lock leaf (`internal/ops/reviewrecord.go`, `reviewlock_unix.go`, `reviewlock_windows.go`) to refuse hard-linked lock leaves (`nlink > 1` via `Stat_t.Nlink` on Unix and `ByHandleFileInformation.NumberOfLinks` on Windows) with `ErrPathEscape` before truncating, writing owner metadata, or unlinking on release; handle Windows `ERROR_ACCESS_DENIED` (`syscall.Errno(5)`) during the close-then-remove delete-pending window via bounded retry and map contention on a regular lock leaf to `ErrRecordingActive`; and lower-case (`strings.ToLower`) the basename of `.<manifest>.review.lock` while keeping `.<manifest>.review-pending.json` case-preserving and accepting a case-variant pending marker in `prepareRecording`/`RecoverReviewRecording` only when `os.SameFile` proves the two manifest paths are filesystem aliases on a case-insensitive filesystem (preserving distinct pending identities for `Demo-Plan-Review.md` and `demo-plan-review.md` on case-sensitive filesystems).
2. **`A0FBAC76` (`medium`, `bug`, PR #52 `PRRT_kwDOVWDC_s6xwwJh`)**: Make newly created directories durable in `internal/ops/reviewrecord.go` (`mkdirAllDurable`) by creating missing ancestor directories under `realRoot` one level at a time and calling `syncDirDurable` on each newly created directory's parent before relying on its contents.
3. **`AA7B7BB0` (`high`, `bug`, PR #52 local SEC-4)**: Restrict the write and read surface of `review_record-result` and `review_recover-recording` (`internal/ops/reviewops.go`, `internal/ops/reviewrecord.go`) by deriving the allowed documentation roots from the workspace's trusted `.gsd/config.yaml` (`docs.root` default `"docs"`, `docs.subdirectories.plans` default `"plans"`, and `docs.subdirectories.reviews` default `"reviews"`, falling back to `"docs/plans/"` and `"docs/reviews/"` when `.gsd/config.yaml` is absent, matching `internal/verifyworkspace/verify.go:644–661`) so `plan_path` must resolve under `<docs.root>/<plans>/` (`*.md`), `manifest_path` and `artifact_path` must resolve under `<docs.root>/<reviews>/` (`*.md`), and no path component in `plan_path`, `manifest_path`, `artifact_path`, `artifact_body_file`, or configured doc roots may start with `.` (refusing non-conforming paths with `ErrPathEscape` / `PATH_REJECTED`).
4. **`33C5D598` (`medium`, `bug`, PR #52) + folded `9C62388C` (`medium`, `bug`, PR #39)**: Stop the `RecordReviewResult` `rollback` chain immediately at the first hard (non-`ErrAtomicWriteParentSync`) restore/remove error and retain `.review-pending.json` so the manifest on disk never points at a deleted artifact and `RecoverReviewRecording` rolls forward deterministically; treat only `errors.Is(err, fs.ErrNotExist)` as an absent artifact in `RecoverReviewRecording`'s roll-back branch (retaining `.review-pending.json` on any other `os.ReadFile(artifactAbs)` error); unify success-path intent removal onto `removeIntent(p.intentAbs)`; require `revision` (or `plan_revision`) in `checkPlanRevision`; preserve body line endings verbatim in `updatePlanReviewReference`; and document/test Family-A `yaml.Marshal` behavior.
5. **`C084040D` (`high`, `bug`, PR #52 local SEC-2/SEC-3/CR-008/CR-009)**: Make `loadHoldItems` (`internal/gates/holds.go`) fail closed on duplicate `id` across `queue/*.md`, non-bool/non-string `custom_fields.hold` / `on_hold` values (treating any non-nil, non-false structured/numeric value as held), scalar `labels: on-hold` (honored as a single label) or malformed non-string `labels` / non-map `custom_fields` (failed closed); mark `LoadShipmentCoverage` deprecated in favor of `LoadShipmentCoverageChecked`; and check the `gates.LoadDAGFromDirectory(dirs[0])` error in `runGateDAGReadiness` (`internal/cli/cli.go`).
6. **`A39F430D` (`medium`, `task`, PR #52) + `AED6CCCD` (`low`, `task`, PR #52)**: Saturate `int64(bound)+1` in `readHomeZip` and `bound++` in `readOpenFile` (`internal/harnessread/reader.go`) at `math.MaxInt64` / `math.MaxInt`; fix `untrustedSuffix` (`internal/ops/containment.go`) to resolve ancestor prefixes via `filepath.EvalSymlinks` when an absolute candidate uses a symlink, 8.3 short name, or case-variant ancestor spelling above `realRoot`; make `DiscoverReviewVerdictConsumers` (`internal/ops/reviewconsumers.go`) accumulate errors across all tracked surface-root files; make `BuildZip` (`internal/bundle/bundle.go`) refuse symlinks/non-regular entries under `BundledRoots` and bound per-file reads; return `ErrPathEscape` (without `ErrExecShellForbidden`) from `rejectDotDotAfterLink` (`internal/ops/exec.go`); extract maintainability helpers (`stampLockOwner`, `removeFileDurable`, `resolveRoot`, `reviewops.go` deduplication, `reviewrecord_test.go` helpers); and add mid-run cancel/deadline and flood-then-hang tests in `internal/ops/exec_test.go`.
7. **`FD7DA424` (`medium`, `task`, PR #52)**: Add structural enforcement tests in `internal/checkpoint/activation_test.go` pinning Orchestrator's `{{BACKLOG_TOOLS_GUARDED}}` / enumerated `checkpoint.BacklogitTools` frontmatter declaration and Stage's `gsd/review_record-result` and `gsd/review_recover-recording` MCP tool grants.
8. **`543A568A` (`low`, `task`, PR #52) + folded `4D600C75` (`low`, `task`, `192-S`) + `9C58AB4D` (`low`, `task`, PR #52)**: Clarify P-004 Go RED convention, production-stub marker attribution, and Postcondition evidence fields plus P-002/P-004 `harness-surface:none` code-route semantics in `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, `templates/skills/harness-architect/SKILL.md.tmpl`, and `.github/skills/harness-architect/SKILL.md`; add `RECORDING_ACTIVE` refusal guidance to `templates/skills/plan-review/SKILL.md.tmpl` and `.github/skills/plan-review/SKILL.md`; update `.github/skills/install-harness/SKILL.md` (~L278) and `internal/verifyworkspace/verify.go` (~L858) for Orchestrator's use of `{{BACKLOG_TOOLS_GUARDED}}`; add the `224-S` entry to `CHANGELOG.md`; append the `FILE_FLAG_DELETE_ON_CLOSE` supersession note to `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md`; resolve `.github/agents/_ship.agent.md` L1043 literal `{{DEFAULT_BRANCH}}` to `main`; and refresh `.gsd/harness-manifest.yaml` checksums.

## Requirements & Traceability Matrix

| Requirement ID | Source Stash / Thread | Description | Target Unit |
|---|---|---|---|
| **R1** | `03D7E481` (a), `PRRT_kwDOVWDC_s6xwwJJ`, `AED6CCCD` (a) | Refuse hard-linked lock leaves (`Stat_t.Nlink > 1` on Unix, `ByHandleFileInformation.NumberOfLinks > 1` on Windows) with `ErrPathEscape` before truncating, writing owner metadata, or unlinking on release; extract shared `stampLockOwner` helper and remove redundant outer `rejectUnsafeLockLeaf` call | Unit 1 (`218.001-T`) |
| **R2** | `03D7E481` (b) | On Windows, handle `ERROR_ACCESS_DENIED` (`syscall.Errno(5)`) during close-then-remove delete-pending races by re-checking `rejectUnsafeLockLeaf(lockAbs)`, retrying within a bounded window (`lockOpenAttempts = 8`), and mapping contention on an existing regular lock file to `ErrRecordingActive` | Unit 1 (`218.001-T`) |
| **R3** | `03D7E481` (c), `PRRT_kwDOVWDC_s6x1OHb` | Case-fold (`strings.ToLower`) the basename in `manifestLockRel` while keeping `pendingIntentRel` case-preserving and using an `os.SameFile`-backed alias check (`findPendingIntentForManifest` / `manifestPathsAlias`) in `prepareRecording` and `RecoverReviewRecording` so `Demo-Plan-Review.md` and `demo-plan-review.md` remain distinct on case-sensitive filesystems while sharing one lock and pending-intent identity when proven to be filesystem aliases on case-insensitive filesystems | Unit 1 (`218.001-T`) |
| **R4** | `AA7B7BB0`, `PRRT_kwDOVWDC_s6x1OIT` | Restrict `review_record-result` and `review_recover-recording` by deriving allowed plans and reviews roots from trusted `.gsd/config.yaml` (`docs.root` default `"docs"`, `docs.subdirectories.plans` default `"plans"`, `docs.subdirectories.reviews` default `"reviews"`, falling back to `"docs/plans/"` and `"docs/reviews/"` when `.gsd/config.yaml` is absent) so `plan_path` must resolve under `<docs.root>/<plans>/` (`*.md`), `manifest_path` and `artifact_path` must resolve under `<docs.root>/<reviews>/` (`*.md`), and no component of `plan_path`, `manifest_path`, `artifact_path`, `artifact_body_file`, or configured doc roots starts with `.` (`ErrPathEscape` / `PATH_REJECTED`) | Unit 2 (`218.002-T`) |
| **R5** | `A0FBAC76`, `PRRT_kwDOVWDC_s6xwwJh` | Create missing ancestor directories in `acquireManifestLock`, `createExclusive`, and `recordReviewResult` via `mkdirAllDurable(realRoot, dirAbs)` which creates each missing directory component below `realRoot` and calls `syncDirDurable` on its parent directory | Unit 2 (`218.002-T`) |
| **R6** | `33C5D598` (a-c), `9C62388C` (a-c), `AED6CCCD` (b-e) | Stop `rollback` at the first hard (non-`ErrAtomicWriteParentSync`) error and retain `.review-pending.json`; treat only `fs.ErrNotExist` as absent in `RecoverReviewRecording` roll-back `os.ReadFile(artifactAbs)`; use `removeIntent` on the commit path; require `revision` (or `plan_revision`) in `checkPlanRevision`; preserve body line endings in `updatePlanReviewReference`; extract `resolveRoot` and `removeFileDurable` helpers and deduplicate `reviewops.go` / `reviewrecord_test.go` | Unit 2 (`218.002-T`) |
| **R7** | `C084040D` (a-d) | Fail closed on duplicate `id` across `queue/*.md`, non-bool/non-string `custom_fields.hold` / `on_hold` (treated as held), scalar `labels: on-hold` (honored) or malformed `labels` / `custom_fields` (failed closed) in `internal/gates/holds.go`; mark `LoadShipmentCoverage` deprecated; and check `gates.LoadDAGFromDirectory` error in `runGateDAGReadiness` (`internal/cli/cli.go`) | Unit 3 (`218.003-T`) |
| **R8** | `A39F430D` (a-f), `AED6CCCD` (f-g), `9C58AB4D` (b `verify.go`) | Saturate `MaxFileBytes` +1 lookahead in `internal/harnessread/reader.go`; resolve symlink/short-name/case-variant ancestor prefixes in `untrustedSuffix` (`internal/ops/containment.go`); aggregate per-file errors in `DiscoverReviewVerdictConsumers` (`internal/ops/reviewconsumers.go`); refuse symlinks and bound reads in `BuildZip` (`internal/bundle/bundle.go`); return `ErrPathEscape` only from `rejectDotDotAfterLink` (`internal/ops/exec.go`) with mid-run cancel/flood-hang tests in `internal/ops/exec_test.go`; and update `internal/verifyworkspace/verify.go` (~L858) comment | Unit 4 (`218.004-T`) |
| **R9** | `FD7DA424` | Add `TestOrchestratorToolDeclarationsAreGuarded` and `TestStageDeclaresReviewOperationMCPTools` in `internal/checkpoint/activation_test.go` and include `.github/agents/_orchestrator.agent.md` in `TestManifestReportsNoDriftForActivatedSurfaces` | Unit 5 (`218.005-T`) |
| **R10** | `543A568A`, `4D600C75`, `9C58AB4D` (a-e) | Update `workflow-policies.md(.tmpl)` (P-002, P-004, Amendment Log `1.42.0`), `harness-architect/SKILL.md(.tmpl)`, `plan-review/SKILL.md(.tmpl)`, `.github/skills/install-harness/SKILL.md`, `CHANGELOG.md`, `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md`, `.github/agents/_ship.agent.md` (L1043), and `.gsd/harness-manifest.yaml` checksums | Unit 6 (`218.006-T`) |

## Implementation Units

### Unit 1 (`218.001-T`): Per-Manifest Review Lock Hard-Link Refusal, Windows Delete-Pending Contention Mapping, and Case-Folded Lock/Intent Identity

* **Source Stash IDs**: `03D7E481` (`high`, `bug`), `AED6CCCD` item (a) (`low`, `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **File Budget**:
  - `internal/ops/reviewlock_unix.go`
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/reviewrecord.go`
  - `internal/ops/reviewrecord_test.go`
* **Implementation Details**:
  1. **Hard-link lock leaf refusal (`03D7E481` a)**:
     - On Unix (`internal/ops/reviewlock_unix.go`): after `f.Stat()` (`fdStat`) and after `os.Lstat(lockAbs)` (`pathStat`), inspect `sys, ok := fdStat.Sys().(*syscall.Stat_t)` and `psys, ok2 := pathStat.Sys().(*syscall.Stat_t)`. If `(ok && sys.Nlink > 1) || (ok2 && psys.Nlink > 1)`, unlock (if locked), close `f`, and return `fmt.Errorf("%w: review lock file is multiply linked (nlink > 1)", ErrPathEscape)` without truncating, writing metadata, or unlinking `lockAbs`. Also in `release`, verify `curSys, ok := cur.Sys().(*syscall.Stat_t); !ok || curSys.Nlink == 1` before calling `os.Remove(lockAbs)`.
     - On Windows (`internal/ops/reviewlock_windows.go`): after `syscall.GetFileInformationByHandle(h, &info)`, check `if info.NumberOfLinks > 1`; if true, call `syscall.CloseHandle(h)` and return `fmt.Errorf("%w: review lock file is multiply linked (nlink=%d)", ErrPathEscape, info.NumberOfLinks)` without truncating, writing metadata, or unlinking `lockAbs`. In `release`, inspect link count before unlinking (or unlink only when `rejectUnsafeLockLeaf(lockAbs) == nil` and not multiply-linked).
  2. **Windows `ERROR_ACCESS_DENIED` delete-pending contention retry/mapping (`03D7E481` b)**:
     - In `internal/ops/reviewlock_windows.go`, define `errorAccessDenied = syscall.Errno(5)` and `lockOpenAttempts = 8`.
     - Wrap the `rejectUnsafeLockLeaf` + `syscall.CreateFile` sequence in a retry loop (`for attempt := 0; attempt < lockOpenAttempts; attempt++`):
       - When `syscall.CreateFile` fails with `errors.Is(err, errorSharingViolation)`: return `nil, ErrRecordingActive` immediately.
       - When `syscall.CreateFile` fails with `errors.Is(err, errorAccessDenied)`:
         - First call `if uerr := rejectUnsafeLockLeaf(lockAbs); uerr != nil { return nil, uerr }` so a directory or reparse point at `lockAbs` still fails with `ErrPathEscape`.
         - Next check `_, lerr := os.Lstat(lockAbs)`: if `lerr == nil` (the regular lock file exists on disk — e.g., held or in Windows delete-pending state during a concurrent holder's close-then-remove) or `errors.Is(lerr, fs.ErrNotExist)` after a prior iteration saw it, sleep briefly (`time.Sleep(2 * time.Millisecond)`) and retry; if all `lockOpenAttempts` fail with `errorAccessDenied` while `os.Lstat(lockAbs)` reports an existing regular file, return `nil, ErrRecordingActive`. If `os.Lstat(lockAbs)` reports `fs.ErrNotExist` on the first attempt and `CreateFile` still fails with `errorAccessDenied` (e.g., parent directory ACL denies creation), return `fmt.Errorf("record review: open lock file: %w", err)` (`RECORDING_FAILED`).
  3. **Case-folded lock and alias-aware intent-marker identity (`03D7E481` c, `PRRT_kwDOVWDC_s6x1OHb`)**:
     - In `internal/ops/reviewrecord.go`, update `manifestLockRel(manifestRel string)` to lower-case the basename (`"." + strings.ToLower(path.Base(manifestRel)) + ".review.lock"`) so concurrent writers contend on a single lock name even before the manifest exists on case-insensitive filesystems, while keeping `pendingIntentRel(manifestRel string)` case-preserving (`"." + path.Base(manifestRel) + ".review-pending.json"`).
     - Add `manifestPathsAlias(realRoot, relA, relB string) bool` and `findPendingIntentForManifest(realRoot, mRel string) (string, error)` in `internal/ops/reviewrecord.go`:
       - When `relA == relB`, they are identical (`true`).
       - When `relA != relB` and `strings.EqualFold(relA, relB)`: check whether `absA := filepath.Join(realRoot, filepath.FromSlash(relA))` and `absB := filepath.Join(realRoot, filepath.FromSlash(relB))` (or their corresponding `.review-pending.json` marker paths in the same parent directory when the manifest file has not yet been written) resolve to the same underlying inode/file via `os.Stat` + `os.SameFile(stA, stB)`.
       - In `prepareRecording` and `RecoverReviewRecording`, look up the exact `pendingIntentRel(mRel)` first; if absent on disk, scan `filepath.Dir(manifestAbs)` for a case-variant `.<base>.review-pending.json` (`strings.EqualFold`) and treat it as belonging to `mRel` **if and only if** `manifestPathsAlias` (`os.SameFile`) proves the two spellings alias the same filesystem entry in that directory; in `RecoverReviewRecording`, require `in.Manifest == mRel || manifestPathsAlias(realRoot, in.Manifest, mRel)`.
       - On a case-sensitive filesystem (or simulated distinct-file test hook), `Demo-Plan-Review.md` and `demo-plan-review.md` have distinct `.Demo-Plan-Review.md.review-pending.json` and `.demo-plan-review.md.review-pending.json` markers, so recovery for `demo-plan-review.md` after a crash on `Demo-Plan-Review.md` returns `"noop"` without touching `Demo-Plan-Review.md`'s pending marker or deleting its referenced artifact.
  4. **Shared `stampLockOwner` helper and lock-tail cleanup (`AED6CCCD` a)**:
     - In `internal/ops/reviewrecord.go`, add `func stampLockOwner(f *os.File, release func()) error` that truncates `f` to 0 and writes `lockOwnerMetadata()` at offset 0 (calling `release()` on error), and call `stampLockOwner(f, release)` from both `reviewlock_unix.go` and `reviewlock_windows.go`.
     - Remove the redundant outer `rejectUnsafeLockLeaf(lockAbs)` call in `acquireManifestLock` (`acquireOSLockFile` already calls `rejectUnsafeLockLeaf(lockAbs)` at the start of each attempt), and simplify the post-`Flock` `os.Lstat(lockAbs)` error check in `reviewlock_unix.go`.
* **Acceptance Criteria**:
  1. Planting a hard link (`os.Link`) at `.<manifest>.review.lock` to a regular file inside or outside the workspace causes both `RecordReviewResult` and `RecoverReviewRecording` to fail with `ErrPathEscape` (`PATH_REJECTED`), leaving the linked target file's bytes and link count completely untouched.
  2. On Windows, a contender encountering transient `ERROR_ACCESS_DENIED` during a concurrent holder's release retries and either acquires the lock or returns `ErrRecordingActive` (`RECORDING_ACTIVE`), never a false `RECORDING_FAILED`, while a directory or reparse point at `lockAbs` still returns `ErrPathEscape`.
  3. Case-variant manifest spellings (`docs/reviews/Demo-Plan-Review.md` vs `docs/reviews/demo-plan-review.md`) contend on the same `.demo-plan-review.md.review.lock` and, when `os.SameFile` proves they alias the same file on a case-insensitive filesystem, share pending-intent recovery; when `Demo-Plan-Review.md` crashes after persisting its roster and `demo-plan-review.md` is a separate non-aliased manifest (two-manifest crash/recovery regression case), `RecoverReviewRecording` for `demo-plan-review.md` is a `noop` that leaves `Demo-Plan-Review.md`'s `.Demo-Plan-Review.md.review-pending.json` marker and referenced artifact untouched.
  4. `go test -count=1 ./internal/ops/...` passes on Windows and (via cross-compiled `GOOS=linux` test binary under WSL) on Linux.

---

### Unit 2 (`218.002-T`): Review-Recorder Write-Surface Allow-List, Durable Ancestor Directory Creation, Rollback/Recovery Hard-Error Ordering, and Maintainability Helpers

* **Source Stash IDs**: `AA7B7BB0` (`high`, `bug`), `A0FBAC76` (`medium`, `bug`), `33C5D598` (`medium`, `bug`), `9C62388C` (`medium`, `bug`), `AED6CCCD` items (b)-(e) (`low`, `task`)
* **Size / Complexity**: `M` / `medium` (~1.75 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `218.001-T` (`blocks` — shares `internal/ops/reviewrecord.go` and `internal/ops/reviewrecord_test.go`)
* **File Budget**:
  - `internal/ops/reviewops.go`
  - `internal/ops/reviewops_test.go`
  - `internal/ops/reviewrecord.go`
  - `internal/ops/reviewrecord_test.go`
* **Implementation Details**:
  1. **Config-aware write-surface allow-list (`AA7B7BB0`, `PRRT_kwDOVWDC_s6x1OIT`)**:
     - Add `resolveAllowedReviewDocRoots(realRoot string) (plansPrefix, reviewsPrefix string, err error)` and `validateReviewSurfacePath(realRoot, slashRel, role string) error` in `internal/ops/reviewrecord.go` returning errors wrapping `ErrPathEscape` (so `reviewErrorResult` maps them to `PATH_REJECTED`):
       - Derive allowed documentation roots from the workspace's trusted `.gsd/config.yaml` (matching `internal/verifyworkspace/verify.go:644–661`): default `docsRoot = "docs"`, `plansSubdir = "plans"`, `reviewsSubdir = "reviews"`. When `.gsd/config.yaml` exists under `realRoot` (resolved via `ResolveContainedPath(realRoot, ".gsd/config.yaml")` with a bounded read; if absent with `fs.ErrNotExist`, use the defaults), parse `docs.root`, `docs.subdirectories.plans`, and `docs.subdirectories.reviews`. Validate that `docsRoot`, `plansSubdir`, and `reviewsSubdir` are clean, non-empty relative slash paths (`path.Clean(v) == v`, no leading `"/"`, no `".."` segments, and no dot-prefixed segments `!strings.HasPrefix(comp, ".")`), returning an error wrapping `ErrPathEscape` if `.gsd/config.yaml` is malformed or configures an unsafe/dot-prefixed path. Compute `plansPrefix = docsRoot + "/" + plansSubdir + "/"` and `reviewsPrefix = docsRoot + "/" + reviewsSubdir + "/"`.
       - Reject any path component in `strings.Split(slashRel, "/")` that is empty or starts with `"."` (`strings.HasPrefix(comp, ".")`), preventing writes or reads under `.git/`, `.github/`, `.gsd/`, `.vscode/`, or dot-files.
       - Require `strings.HasSuffix(strings.ToLower(slashRel), ".md")` and `len(path.Base(slashRel)) > len(".md")`.
       - When `role == "plan"`, require `strings.HasPrefix(slashRel, plansPrefix)`.
       - When `role == "manifest"` or `role == "artifact"`, require `strings.HasPrefix(slashRel, reviewsPrefix)`.
     - Call `validateReviewSurfacePath(realRoot, mRel, "manifest")` in `acquireManifestLock` and `RecoverReviewRecording` before creating directories or opening lock files, and call `validateReviewSurfacePath` for `planRel` (`"plan"`), `manifestRel` (`"manifest"`), and `artifactRel` (`"artifact"`) in `prepareRecording` (and in `RecoverReviewRecording` for `in.Artifact` and `in.Plan`).
     - In `ReviewRecordResultSpec` (`internal/ops/reviewops.go`), after resolving `artifact_body_file` via `ResolveContainedPath(root, bodyFile)` (or `containedRel`), reject any path whose workspace-relative slash path has a dot-prefixed component (`strings.HasPrefix(comp, ".")`), returning `reviewRefusal("PATH_REJECTED", ...)`.
  2. **Durable creation of missing ancestor directories (`A0FBAC76`)**:
     - Add `mkdirAllDurable(realRoot, dirAbs string) error` in `internal/ops/reviewrecord.go`:
       - Verify `dirAbs` is lexically within `realRoot` (`filepath.Rel(realRoot, dirAbs)`). If `rel == "."`, return `nil`.
       - Walk each component of `rel` from `realRoot` downward (`cur = filepath.Join(cur, comp)`):
         - Check `st, err := os.Stat(cur)`; if `err == nil && st.IsDir()`, continue to next component.
         - Call `if err := os.Mkdir(cur, 0o755); err != nil && !errors.Is(err, fs.ErrExist) { return err }`.
         - Immediately call `if err := syncDirDurable(filepath.Dir(cur)); err != nil { return err }` so the newly created directory's entry in its parent is durable before descending or writing files inside `cur`.
     - Replace `os.MkdirAll` in `acquireManifestLock`, `createExclusive` (or its caller), and `recordReviewResult` (`recordStepArtifact`) with `mkdirAllDurable(realRoot, ...)`.
  3. **Rollback hard-error ordering, recovery `ReadFile` error handling, `removeIntent` unification, and frontmatter helpers (`33C5D598` + `9C62388C` + `AED6CCCD` b-e)**:
     - In `rollback` (`internal/ops/reviewrecord.go`): execute reverse-order restoration (`wrote.plan`, `wrote.manifest`, `wrote.artifact`). After each step, if the step returned a hard error (`err != nil && !errors.Is(err, ErrAtomicWriteParentSync)`), append `err` to `rerrs` and **stop the rollback chain immediately** (do not execute subsequent rollback steps that would delete `p.manifestAbs` or `p.artifactAbs` while a later surface still references them), retaining `.review-pending.json` so `RecoverReviewRecording` can roll forward deterministically. If a step returns `ErrAtomicWriteParentSync`, append `err` to `rerrs` and continue rolling back earlier steps while retaining `.review-pending.json`.
     - In `RecoverReviewRecording`'s roll-back branch: change `if art, err := os.ReadFile(artifactAbs); err == nil` to handle `err != nil`: when `errors.Is(err, fs.ErrNotExist)`, `unlinked` stays `false`; when `err != nil` and `!errors.Is(err, fs.ErrNotExist)`, return `"", fmt.Errorf("recover: read orphan artifact: %w", err)` and retain `.review-pending.json`.
     - At the end of `recordReviewResult` (after `recordStepFinish`): call `removeIntent(p.intentAbs)` instead of bare `os.Remove(p.intentAbs)` so the commit path durably syncs the intent directory too.
     - In `checkPlanRevision`: check `v, ok := top["revision"]` (falling back to `v, ok = top["plan_revision"]` if `"revision"` is absent); if neither key is present in plan frontmatter, return `"", fmt.Errorf("%w: plan frontmatter is missing revision", ErrReviewResultInvalid)`.
     - In `splitPlan` and `updatePlanReviewReference`: detect `eol` from the opening frontmatter fence (`strings.HasPrefix(text, "---\r\n")` vs `"---\n"`) rather than `strings.Contains(text, "\r\n")` over the entire file, and join only the frontmatter lines with `eol` while preserving `rest` (the plan body after the closing fence) byte-for-byte without replacing `\n` across `rest`.
     - Extract `resolveRoot(root string) (string, error)` and `removeFileDurable(p string) error` in `internal/ops/reviewrecord.go`; move `recordSteps` to `internal/ops/reviewrecord_test.go`; simplify `sha256Hex(art) != in.ArtifactSHA256`; deduplicate `reviewops.go` workspace/dispatch-mode helpers; and add `absOf`, `intentAbsFor`, and `attemptFor` test helpers in `internal/ops/reviewrecord_test.go`.
* **Acceptance Criteria**:
  1. `RecordReviewResult`, `RecoverReviewRecording`, and `review_record-result` / `review_recover-recording` reject `plan_path` outside `<docs.root>/<plans>/**/*.md` (default `docs/plans/**/*.md`), `manifest_path` or `artifact_path` outside `<docs.root>/<reviews>/**/*.md` (default `docs/reviews/**/*.md`), and any dot-prefixed component (`.git/hooks/pre-commit.md`, `.github/workflows/x.md`, `.gsd/x.md`, `artifact_body_file: ".gsd/config.yaml"`, or a dot-prefixed `docs.root` in `.gsd/config.yaml`) with `ErrPathEscape` / `PATH_REJECTED`, while a workspace with a custom `.gsd/config.yaml` layout (e.g. `docs.root: "knowledge"`, `docs.subdirectories.plans: "design"`) succeeds in recording and recovering `knowledge/design/example-plan.md` and `knowledge/reviews/example-plan-review.md`.
  2. Creating a missing manifest directory or nested artifact directory (`docs/reviews/sub/history/attempt-01.md`) syncs the parent of every newly created directory component via `syncParentDir`, and a failure-injected parent sync on a newly created directory fails closed with `ErrAtomicWriteParentSync`.
  3. When plan or manifest restore fails with a hard error during `rollback`, `rollback` stops immediately without deleting `p.artifactAbs`, retains `.review-pending.json`, and a subsequent `RecoverReviewRecording` rolls forward cleanly; when `os.ReadFile(artifactAbs)` fails with a non-`ErrNotExist` error during roll-back recovery, `.review-pending.json` is retained.
  4. `checkPlanRevision` rejects a plan missing `revision`/`plan_revision`, and `updatePlanReviewReference` preserves mixed CRLF/LF line endings in the plan body verbatim.

---

### Unit 3 (`218.003-T`): Fail-Closed Hold-Scan Duplicate-ID & Value-Shape Hardening, `LoadShipmentCoverage` Deprecation, and `runGateDAGReadiness` Error Check

* **Source Stash IDs**: `C084040D` (`high`, `bug`)
* **Size / Complexity**: `M` / `medium` (~1.25 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **File Budget**:
  - `internal/gates/holds.go`
  - `internal/gates/holds_test.go`
  - `internal/cli/cli.go`
  - `internal/cli/holds_cli_test.go`
* **Implementation Details**:
  1. **Duplicate `id` detection across `queue/*.md` (`C084040D` a)**:
     - In `loadHoldItems(queueDir string)` (`internal/gates/holds.go`), before `items[it.id] = it`, check `if _, exists := items[it.id]; exists { return nil, fmt.Errorf("queue entry %s: duplicate id %q in frontmatter", e.Name(), it.id) }`.
  2. **Fail-closed `labels` and `custom_fields` shape handling (`C084040D` b)**:
     - Add `parseHoldLabels(v any) ([]string, error)` in `internal/gates/holds.go`:
       - `nil`: `nil, nil`
       - `string`: if `strings.TrimSpace(v) == ""` return `nil, nil`; otherwise split comma-separated tokens (or return single trimmed token) so scalar `labels: on-hold` is honored!
       - `[]string`: return `v, nil`
       - `[]any`: verify every element is a `string` (returning an error `malformed labels in frontmatter: non-string element` if any element is a map/int/bool/nil).
       - Any other type (`map[string]any`, `int`, `bool`): return `nil, errors.New("malformed labels in frontmatter")`.
     - In `loadHoldItems`: if `fm["custom_fields"] != nil`, verify `cf, ok := fm["custom_fields"].(map[string]any)` and return `fmt.Errorf("queue entry %s: malformed custom_fields in frontmatter", e.Name())` if `!ok`.
     - In `customFieldHeld(v any)`:
       - `nil`: `false, ""`
       - `bool`: `t, "true"` (when `t` is true, else `false, ""`)
       - `string`: trimmed lower-case `""`, `"false"`, `"none"` -> `false, ""`; any other string -> `true, s`
       - Any other non-nil value (`map[string]any`, `[]any`, `int`, `int64`, `float64`, etc., e.g. `hold: {reason: "x"}` or `hold: 1`): return `true, fmt.Sprint(v)` so non-bool/non-string hold values fail closed as held.
  3. **Deprecate `LoadShipmentCoverage` (`C084040D` c)**:
     - Add `// Deprecated: use LoadShipmentCoverageChecked, which returns errors instead of an empty map.` on `LoadShipmentCoverage` in `internal/gates/holds.go`, and update test call sites in `internal/gates/holds_test.go` to call `LoadShipmentCoverageChecked`.
  4. **Check `LoadDAGFromDirectory` error in `runGateDAGReadiness` (`C084040D` d)**:
     - In `internal/cli/cli.go` (`runGateDAGReadiness`, ~L1049), capture `nodes, dagErr := gates.LoadDAGFromDirectory(dirs[0])`. If `dagErr != nil` and `herr == nil`, set `herr = fmt.Errorf("dag load: %w", dagErr)` so `runGateDAGReadiness` takes the `herr != nil` degraded branch (`status: "degraded"`, `authorizes_claim: false`, `next_eligible: nil`) rather than reporting `status: "ok"` from partial DAG data.
* **Acceptance Criteria**:
  1. Two `queue/*.md` files carrying the same frontmatter `id` cause `EvaluateWorkspaceHolds` and `LoadShipmentCoverageChecked` to return a non-nil duplicate-ID error (surfacing `STASH_HOLD_SCAN_UNAVAILABLE` in `pre_claim` and `status: "degraded"` in `dag-readiness`).
  2. A queue item with `custom_fields: {hold: {reason: "wait"}}` or `custom_fields: {on_hold: 1}` or scalar `labels: on-hold` is treated as held (`SHIPMENT_ON_HOLD`), and a queue item with non-string slice elements in `labels` or non-map `custom_fields` fails closed (`STASH_HOLD_SCAN_UNAVAILABLE`).
  3. `LoadShipmentCoverage` carries a Go `// Deprecated:` comment and all tests in `internal/gates/holds_test.go` use `LoadShipmentCoverageChecked`.
  4. When `gates.LoadDAGFromDirectory` returns an error in `runGateDAGReadiness`, `gsd gate dag-readiness --json` reports `status: "degraded"` with `authorizes_claim: false`.

---

### Unit 4 (`218.004-T`): Bounded-Read Overflow Saturation, `untrustedSuffix` Ancestor Resolution, Consumer Inventory Resilience, `BuildZip` Symlink Refusal, and Exec Error/Timeout Hardening

* **Source Stash IDs**: `A39F430D` (`medium`, `task`), `AED6CCCD` items (f)-(g) (`low`, `task`), `9C58AB4D` item (b `verify.go` comment) (`low`, `task`)
* **Size / Complexity**: `M` / `medium` (~1.75 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **File Budget**:
  - `internal/harnessread/reader.go`
  - `internal/harnessread/reader_test.go`
  - `internal/ops/containment.go`
  - `internal/ops/containment_test.go`
  - `internal/ops/reviewconsumers.go`
  - `internal/ops/reviewconsumers_test.go`
  - `internal/ops/exec.go`
  - `internal/ops/exec_test.go`
  - `internal/bundle/bundle.go`
  - `internal/bundle/bundle_test.go`
  - `internal/verifyworkspace/verify.go`
* **Implementation Details**:
  1. **Bounded-read +1 lookahead saturation (`A39F430D` a)**:
     - In `internal/harnessread/reader.go` (`readHomeZip` and `readOpenFile`), saturate the +1 lookahead at `math.MaxInt64` / `math.MaxInt` (e.g., `limit := int64(math.MaxInt64); if int64(bound) < math.MaxInt64 { limit = int64(bound) + 1 }` in `readHomeZip`, and `if bound < math.MaxInt { bound++ }` in `readOpenFile`) so `MaxFileBytes: math.MaxInt` or `MaxTotalBytes: math.MaxInt` never overflows to a negative number.
  2. **`untrustedSuffix` ancestor resolution & cross-platform name-rule documentation (`A39F430D` b, d)**:
     - In `internal/ops/containment.go` (`untrustedSuffix`): when `filepath.IsAbs(candidate)` does not match `absRoot` or `realRoot` by textual prefix, walk `candidate`'s ancestor prefixes from the volume root downward and resolve each existing prefix with `filepath.EvalSymlinks`; when a prefix resolves to `realRoot` (`resolvedPrefix == realRoot` or `runtime.GOOS == "windows" && strings.EqualFold(resolvedPrefix, realRoot)`), return only the suffix of `candidate` below that prefix. If no prefix resolves to `realRoot` (the candidate is genuinely outside the root), return ` ""` (or let `walkResolve` + `!lexicallyWithin(realRoot, resolved)` reject it as outside the workspace root without falsely blaming an ancestor device name).
     - Document on `ResolveContainedPath` / `rejectUnsafeNames` that the reserved-name, trailing-dot/space, and `:` rules intentionally apply on all OSes to relative components inside the workspace root so repository paths stay portable across Windows and POSIX checkouts (`A39F430D` d).
  3. **`DiscoverReviewVerdictConsumers` error aggregation (`A39F430D` c)**:
     - In `internal/ops/reviewconsumers.go`, accumulate per-file containment or read errors across all tracked surface-root files (`var errs []error`) instead of returning on the first offending file, and return `errors.Join(errs...)` if `len(errs) > 0`.
  4. **`BuildZip` symlink refusal and bounded file reads (`A39F430D` e)**:
     - In `internal/bundle/bundle.go` (`BuildZip`): use `os.Lstat(full)` on each `BundledRoots` entry (returning an error if `info.Mode()&os.ModeSymlink != 0`), and inside `filepath.WalkDir`, return an explicit error if `d.Type()&os.ModeSymlink != 0` or `!d.Type().IsRegular()`, and read each bundled file with `DefaultMaxBundleFileBytes` bound (`io.LimitReader(f, DefaultMaxBundleFileBytes+1)`) rather than an unbounded `os.ReadFile`.
  5. **`rejectDotDotAfterLink` error classification and `ExecFixedArgv` cancel/flood-hang tests (`A39F430D` f, `AED6CCCD` f-g, `9C58AB4D` b)**:
     - In `internal/ops/exec.go` (`rejectDotDotAfterLink`), return `fmt.Errorf("%w: ambiguous working directory %q (\"..\" after a symlink)", ErrPathEscape, dir)` wrapping `ErrPathEscape` only (not `ErrExecShellForbidden`).
     - Update `TestExecFixedArgv_RejectsDotDotInDirAfterSymlink` in `internal/ops/exec_test.go` to assert `errors.Is(err, ErrPathEscape) && !errors.Is(err, ErrExecShellForbidden)`, and add tests for mid-run context deadline/cancellation (`GSD_OPS_EXEC_SLEEP_MS`) and output flood-then-hang cancellation (`GSD_OPS_EXEC_FLOOD_HANG=1`).
     - Update the comment in `internal/verifyworkspace/verify.go` (~L858) from `// Stage/Ship never declare the raw create tool...` to `// Stage, Ship, and the Orchestrator never declare the raw create tool...`.
* **Acceptance Criteria**:
  1. `Reader.ReadBytes` in `internal/harnessread` succeeds when `ReadLimits{MaxFiles: 10, MaxFileBytes: math.MaxInt, MaxTotalBytes: math.MaxInt}` is used for both directory and ZIP-backed reads without integer overflow.
  2. `ResolveContainedPath` accepts an absolute candidate path inside a workspace root whose parent directory outside the workspace has a Windows-reserved stem (e.g. `/tmp/aux/workspace/docs/file.md` accessed via symlink or short-name alias), while still rejecting `aux.md` inside the workspace root.
  3. `DiscoverReviewVerdictConsumers` reports all offending surface-root paths when multiple tracked surface-root files fail validation; `BuildZip` refuses symlinks under `BundledRoots` and bounds per-file reads.
  4. `ExecFixedArgv` returns `ErrPathEscape` (and not `ErrExecShellForbidden`) when `ExecSpec.Dir` contains `..` after a symlink, and mid-run context cancellation and flood-then-hang tests pass deterministically.

---

### Unit 5 (`218.005-T`): Structural Enforcement Tests for Orchestrator Guarded Backlogit Tool List and Stage Review MCP Tool Grants

* **Source Stash IDs**: `FD7DA424` (`medium`, `task`)
* **Size / Complexity**: `S` / `low` (~45 minutes)
* **Harness Surface**: `harness-surface:none` (test-only Go file `internal/checkpoint/activation_test.go`; zero production `.go` files modified)
* **Dependencies**: None
* **File Budget**:
  - `internal/checkpoint/activation_test.go`
* **Implementation Details**:
  1. Add `TestOrchestratorToolDeclarationsAreGuarded(t *testing.T)` in `internal/checkpoint/activation_test.go`:
     - Read `templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` via `readRepo`.
     - Verify `templates/agents/_orchestrator.agent.md.tmpl`'s `frontmatterTools` contains `{{BACKLOG_TOOLS_GUARDED}}` and does NOT contain `{{BACKLOG_TOOLS}}`, `backlogit/*`, `'backlogit/*'`, or `RawCreateTool` (`backlogit_create_checkpoint`).
     - Verify `.github/agents/_orchestrator.agent.md`'s `frontmatterTools` contains no `backlogit/*` wildcard and no `RawCreateTool`, and that its `backlogit/<tool>` entries match `BacklogitTools` in order and count (`len(BacklogitTools)`).
  2. Add `TestStageDeclaresReviewOperationMCPTools(t *testing.T)` in `internal/checkpoint/activation_test.go`:
     - Verify both `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` declare `'gsd/review_record-result'` and `'gsd/review_recover-recording'` in `frontmatterTools`.
     - Verify `.mcp.json` `mcpServers.gsd.tools` contains both `"review_record-result"` and `"review_recover-recording"`.
     - Document in comments on the test functions the two residual-risk disclosures required by `FD7DA424`: (a) excluding `backlogit_create_checkpoint` from `tools:` is a tool-declaration control (agents holding `execute` can still invoke the `backlogit` CLI unless governed by the producer inventory/instruction contract), and (b) `verify.go`'s `toolName == "backlogit"` check is an exact case-sensitive match against the canonical registry `tool_name`.
  3. In `TestManifestReportsNoDriftForActivatedSurfaces` (`internal/checkpoint/activation_test.go`), add `".github/agents/_orchestrator.agent.md"` and `"templates/agents/_orchestrator.agent.md.tmpl"` to the `activated` slice and add `".github/agents/_orchestrator.agent.md"` to the mandatory manifest-tracked check slice.
* **Acceptance Criteria**:
  1. `TestOrchestratorToolDeclarationsAreGuarded`, `TestStageDeclaresReviewOperationMCPTools`, and `TestManifestReportsNoDriftForActivatedSurfaces` in `internal/checkpoint/activation_test.go` pass under `go test -count=1 ./internal/checkpoint/...`.
  2. Mutating `_orchestrator.agent.md(.tmpl)` to restore `'backlogit/*'` or `{{BACKLOG_TOOLS}}`, or removing `gsd/review_record-result` / `gsd/review_recover-recording` from `_stage.agent.md(.tmpl)`, deterministically fails the new structural tests.

---

### Unit 6 (`218.006-T`): P-004 Go RED Convention & Stub Attribution, P-002 `harness-surface:none` Code-Route Clarification, `plan-review` `RECORDING_ACTIVE` Guidance, `install-harness` Docs, `224-S` Plan/CHANGELOG Notes, and Manifest Checksums

* **Source Stash IDs**: `543A568A` (`low`, `task`), `4D600C75` (`low`, `task`), `9C58AB4D` (`low`, `task`)
* **Size / Complexity**: `M` / `low` (~1.25 hours)
* **Harness Surface**: `harness-surface:none` (templates, installed mirrors, docs, `CHANGELOG.md`, and `.gsd/harness-manifest.yaml` only; zero `.go` files modified)
* **Dependencies**: `218.005-T` (`blocks` — runs after `activation_test.go` structural checks are in place so manifest checksums are verified end-to-end)
* **File Budget**:
  - `templates/policies/workflow-policies.md.tmpl`
  - `.github/policies/workflow-policies.md`
  - `templates/skills/harness-architect/SKILL.md.tmpl`
  - `.github/skills/harness-architect/SKILL.md`
  - `templates/skills/plan-review/SKILL.md.tmpl`
  - `.github/skills/plan-review/SKILL.md`
  - `.github/skills/install-harness/SKILL.md`
  - `.github/agents/_ship.agent.md`
  - `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md`
  - `CHANGELOG.md`
  - `.gsd/harness-manifest.yaml`
* **Implementation Details**:
  1. **P-002 & P-004 clarifications (`543A568A` + `4D600C75`)** in `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, `templates/skills/harness-architect/SKILL.md.tmpl`, and `.github/skills/harness-architect/SKILL.md`:
     - In **P-002** (`Postcondition` and `Enforcement`): explicitly state that a code-route task declaring `harness-surface:none` (a task whose file budget touches non-docs harness artifacts such as templates, installed mirrors, registries, or `.gsd/harness-manifest.yaml` with no production source module under `src/`, `cmd/`, `internal/`, or `{{SOURCE_DIR}}`) stays on the code route and receives `harness-ready` from `harness-architect` after compilation (`{{BUILD_CHECK_COMMAND}}`) and structural verification without a RED test roster, whereas `harness-verification-gated` applies exclusively to qualified docs-only tasks under the configured docs root.
     - In **P-004** (`Expected-RED roster` items 2 & 4, `Marker Convention`, and `Postcondition`):
       - Define the accepted **Go RED convention** alongside Python `NotImplementedError`: in Python workspaces, each roster test `t` is reported as `ERROR` with `NotImplementedError("<prefix>:<t>")` raised by a production RED-phase stub; in Go workspaces (`go test`), each roster test `t` reaches a production RED-phase stub that either calls `panic("<prefix>:<t>")` or returns an unimplemented sentinel/zero stub causing `go test -run '^TestName$'` to fail on the roster test's specification assertion, with `<prefix>:<t>` recorded per roster test in the RED evidence record. In both languages, the marker/failure must originate from a production RED-phase stub — a test body that raises `NotImplementedError` or calls `panic`/`t.Fatal` with its own marker directly without exercising the production stub is refused.
       - Generalize item 4 (`harness-surface:none`) so `harness-surface:none` is allowed only when a task's file budget contains no production code module (`src/` in Python workspaces, `cmd/` or `internal/` in Go workspaces, or the target workspace's configured `{{SOURCE_DIR}}`).
       - In the **P-004 Postcondition**, state the required per-task RED evidence record fields: the task ID, the exact command run, its native exit code, verbatim failure/error lines and `<prefix>:<t>` marker for each roster test (attributed to the production RED-phase stub), and characterization plus stub-free structural tests listed apart from the roster.
       - Add Amendment Log row `1.42.0` (`{{DATE}}` in `workflow-policies.md.tmpl`, `2026-10-30` in `.github/policies/workflow-policies.md`).
  2. **`plan-review` `RECORDING_ACTIVE` refusal guidance (`9C58AB4D` a)**:
     - In `templates/skills/plan-review/SKILL.md.tmpl` and `.github/skills/plan-review/SKILL.md` (Step 3 item 1), add `RECORDING_ACTIVE` to the list of typed refusal codes (`... RECORDING_PENDING, RECORDING_ACTIVE, ARTIFACT_BODY_INVALID, ARTIFACT_BODY_UNREADABLE`) and state that `RECORDING_ACTIVE` means another recorder or recovery call currently holds the per-manifest OS lock (wait for the active call to finish and retry; do not run `recover-recording` while a live holder is active).
  3. **`install-harness` `{{BACKLOG_TOOLS_GUARDED}}` description (`9C58AB4D` b)**:
     - In `.github/skills/install-harness/SKILL.md` (~L278), update `Agent tool declaration for Stage/Ship:` to `Agent tool declaration for Stage, Ship, and the Orchestrator:`.
  4. **`CHANGELOG.md`, `224-S` plan history note, and `_ship.agent.md` L1043 (`9C58AB4D` c, d, e)**:
     - Add a `224-S` / `217-F` summary entry under `## Unreleased -> ### Changed` in `CHANGELOG.md` covering bounded bundle streaming, fail-closed queue/root hold scanning, per-manifest OS-released review lock (`RECORDING_ACTIVE`), `internal/ops` exec/containment/atomic-write/recorder durability hardening, Stage review MCP grants, and Orchestrator guarded backlogit tool narrowing.
     - Append a supersession note to `source_history` in `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` recording that the shipped Windows lock (`217.003-T`, `internal/ops/reviewlock_windows.go`) omits `FILE_FLAG_DELETE_ON_CLOSE` (superseding the revision-3 note) so a planted target is never deleted on close, and expands lock-leaf hardening and post-`224-S` follow-ups in `225-S` / `218-F`.
     - In `.github/agents/_ship.agent.md` (~L1043), replace `git checkout {{DEFAULT_BRANCH}} (this repo: main)` with `git checkout main`.
  5. **Manifest checksums**:
     - Recompute LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml` for `.github/policies/workflow-policies.md`, `.github/skills/harness-architect/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/skills/install-harness/SKILL.md`, and `.github/agents/_ship.agent.md`.
* **Acceptance Criteria**:
  1. `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` (with placeholders resolved) remain in parity, and `templates/skills/harness-architect/SKILL.md.tmpl` and `templates/skills/plan-review/SKILL.md.tmpl` match their `.github/skills/` mirrors after variable substitution.
  2. `.github/agents/_ship.agent.md` contains zero literal `{{DEFAULT_BRANCH}}` occurrences.
  3. `gsd verify-workspace --workspace . --json` exits 0 with `blockers: []`, `strict_schema_blockers: []`, `warnings: []`, `unresolved: []`, and `skipped: 12` (the workspace baseline for non-`.tmpl` global definitions).
  4. `npx markdownlint-cli2 "docs/decisions/2026-10-30-track8-post224s-hardening-deliberation.md" "docs/plans/2026-10-30-track8-post224s-hardening-plan.md" "CHANGELOG.md"` (or workspace markdownlint gate) passes with 0 errors.

## Plan Hardening

`requires_plan_hardening: "yes"` | `plan_hardening_status: "hardened"`

### 1. Blast-Radius & Cross-Surface Invariant Analysis

This plan touches the `internal/ops` review-recording and containment substrate, `internal/gates/holds.go` and `internal/cli/cli.go`, `internal/harnessread` and `internal/bundle`, `internal/checkpoint/activation_test.go`, and five manifest-tracked harness artifacts (`.github/policies/workflow-policies.md`, `.github/skills/harness-architect/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/skills/install-harness/SKILL.md`, `.github/agents/_ship.agent.md`).

Key invariants preserved:
* **No lock-leaf dereference or hard-link overwrite (`218.001-T`)**: `.review.lock` is never passed through `EvalSymlinks`; symlinks and non-regular files are rejected before and during open; and any regular file with `Nlink > 1` (Unix) or `NumberOfLinks > 1` (Windows) is rejected with `ErrPathEscape` before truncation, metadata write, or unlink.
* **No arbitrary workspace file creation via review operations (`218.002-T`)**: `validateReviewSurfacePath` derives the allowed documentation roots from `.gsd/config.yaml` (`docs.root`, `docs.subdirectories.plans`, `docs.subdirectories.reviews`, defaulting to `docs/plans/` and `docs/reviews/`) and confines `plan_path` to `<docs.root>/<plans>/**/*.md` and `manifest_path`/`artifact_path` to `<docs.root>/<reviews>/**/*.md` with zero dot-prefixed path components, and rejects dot-prefixed components in `artifact_body_file`.
* **No manifest pointing at a deleted artifact after rollback failure (`218.002-T`)**: `rollback` halts at the first hard restore/remove error and retains `.review-pending.json` so `RecoverReviewRecording` rolls forward deterministically.
* **Width Isolation (`218.001-T`..`218.006-T`)**: Units 1–4 are Go production+test tasks (`harness-surface:harness-architect`); Unit 5 is a pure Go test task (`internal/checkpoint/activation_test.go`, `harness-surface:none`); Unit 6 is a pure templates/mirrors/docs/manifest task (`harness-surface:none`) with zero `.go` files.

### 2. Pre-Mortem Failure Modes & Embedded Mitigations

| Failure Mode | Likelihood / Impact | Embedded Mitigation |
|---|---|---|
| **FM-1**: Hard-link check on Unix only checks `fdStat`, missing a race where a second hard link is added before `pathStat`, or `release()` unlinks a file that gained a second link | Medium / High | Check `Nlink > 1` on both `fdStat` and `pathStat` during acquisition AND check `Nlink == 1` in `release()` before `os.Remove(lockAbs)` (Unit 1). |
| **FM-2**: Windows `ERROR_ACCESS_DENIED` mapping converts a directory or reparse point at `lockAbs` (or a read-only parent directory) into `ErrRecordingActive` instead of `ErrPathEscape` / `RECORDING_FAILED` | Medium / High | Re-run `rejectUnsafeLockLeaf(lockAbs)` first on `ERROR_ACCESS_DENIED` (returning `ErrPathEscape` on any symlink/reparse/directory), and only map `ERROR_ACCESS_DENIED` to `ErrRecordingActive` when `os.Lstat(lockAbs)` confirms a regular lock file existed during the retry window (Unit 1). |
| **FM-3**: Tightening `plan_path` / `manifest_path` / `artifact_path` to literal `docs/plans/` and `docs/reviews/` would reject workspaces with custom `docs.root` or `docs.subdirectories` in `.gsd/config.yaml` (`PRRT_kwDOVWDC_s6x1OIT`), while unconditionally lower-casing `.review-pending.json` would merge distinct manifests on case-sensitive filesystems (`PRRT_kwDOVWDC_s6x1OHb`) | Medium / High | Keep `pendingIntentRel` case-preserving and accept case-variant pending markers only when `os.SameFile` proves filesystem aliasing (Unit 1); derive allowed `plans` and `reviews` prefixes from `.gsd/config.yaml` (`docs.root`, `docs.subdirectories.plans`, `docs.subdirectories.reviews`, defaulting to `docs/plans/` and `docs/reviews/` when `.gsd/config.yaml` is absent) and add a non-default layout regression test (Unit 2). |
| **FM-4**: `mkdirAllDurable` fails when `dirAbs` already exists or when `syncParentDir` is injected to fail on an ancestor directory | Medium / Medium | `mkdirAllDurable` walks from `realRoot` down to `dirAbs`, skips existing directories (`os.Stat` is dir), and calls `syncDirDurable(filepath.Dir(cur))` only when `os.Mkdir(cur, 0o755)` creates a new directory (Unit 2). |
| **FM-5**: Modifying `templates/skills/harness-architect/SKILL.md.tmpl` or `templates/skills/plan-review/SKILL.md.tmpl` without matching the rendered mirror in `.github/skills/` causes `gsd verify-workspace` `render-mismatch` blockers | Medium / High | Update template and mirror together using the exact `variables_used` bindings from `.gsd/harness-manifest.yaml`, refresh LF-normalized SHA-256 checksums, and require `gsd verify-workspace --workspace . --json` exit 0 in Unit 6. |

### 3. Verification & Operational Closure Readiness

* **Unit & Integration Test Suite**: `go vet ./...` and `go test -count=1 ./...` must exit 0.
* **Cross-Platform Linux Lock Verification**: Cross-compile `GOOS=linux GOARCH=amd64 go test -c -o .proof-scratch/ops-linux.test ./internal/ops` and run under WSL (`wsl -e /tmp/ops-linux.test -test.run 'TestReviewRecording|TestRecordReviewResult|TestRecoverReviewRecording'`) to verify Unix `Stat_t.Nlink > 1` refusal and `flock` behavior on ext4, removing `.proof-scratch/` before commit.
* **Workspace Verification Baseline**: `gsd verify-workspace --workspace . --json` must exit 0 with `blockers: []`, `strict_schema_blockers: []`, `warnings: []`, `unresolved: []`, and `skipped: 12` (the established workspace baseline for the 12 non-`.tmpl` global definitions).

## Plan Review

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* `review_manifest: docs/reviews/2026-10-30-track8-post224s-hardening-plan-review.md`
* `latest_artifact: docs/reviews/review-history/2026-10-30-track8-post224s-hardening-plan-review-attempt-02.md`
* **Plan Hardening Requirement**: `requires_plan_hardening: "yes"` — satisfied (`plan_hardening_status: "hardened"`).

### Persona Coverage

| Persona | Mode | Verdict | Findings |
|---|---|---|---|
| `constitution-reviewer` | inline pass (`single-agent-declared-degradation`) | PASS | 0 P0/P1/P2 |
| `architecture-strategist` | inline pass (`single-agent-declared-degradation`) | PASS | 0 P0/P1/P2 |
| `scope-boundary-auditor` | inline pass (`single-agent-declared-degradation`) | PASS | 0 P0/P1/P2 |
| `learnings-researcher` | inline pass (`single-agent-declared-degradation`) | PASS | 0 P0/P1/P2 |
| `security-lens-reviewer` | inline pass (`single-agent-declared-degradation`) | PASS | 0 P0/P1/P2 |
| `agent-native-parity-reviewer` | inline pass (`single-agent-declared-degradation`) | PASS | 0 P0/P1/P2 |

### Findings & Gate Decision

* **P0 / P1 / P2 / P3 Findings**: None (PR #54 Copilot review threads `PRRT_kwDOVWDC_s6x1OHb` and `PRRT_kwDOVWDC_s6x1OIT` resolved in revision 2).
* **Runtime Verification & Operational Closure Readiness**: Explicitly covered in `## Plan Hardening` Section 3 (including the `skipped: 12` workspace baseline for `gsd verify-workspace` and WSL Linux lock-path verification).
* **Gate Decision**: **PASS** — plan revision 2 is approved for Feature `218-F` (`218.001-T`..`218.006-T`) and Shipment `225-S`.

