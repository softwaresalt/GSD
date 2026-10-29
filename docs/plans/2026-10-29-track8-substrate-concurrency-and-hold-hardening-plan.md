---
title: "Track 8 Follow-Up: Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants Plan"
description: "Deliver bounded streaming reader API in internal/bundle & internal/harnessread (9152666E), fail-closed queue-item and backlog-root hold scanning in internal/gates/holds.go (F7ECBA29), per-manifest exclusive locking and recorder/recovery liveness coordination in internal/ops/reviewrecord.go (E1A8A538, 610CBAA9), execution & path containment primitive hardening in internal/ops (02D81D6E), and Stage/Orchestrator agent tool declaration updates (A602872A, 730C7684)"
doc_type: plan
date: 2026-10-29
plan_id: "track8-substrate-concurrency-and-hold-hardening"
revision: 6
plan_review_cycles: 6
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "217-F"
shipment_id: "224-S"
deliberation_path: "docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md"
review_manifest: docs/reviews/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review.md
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md covering stash entries 9152666E, F7ECBA29, E1A8A538, 610CBAA9, A602872A, 730C7684, and 02D81D6E"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-01.md"
  - "updated to revision 2 addressing PR #51 inline Copilot review findings PRRT_kwDOVWDC_s6xryAq (race-safe stale-owner lock & killed-subprocess recovery in Unit 3 / 217.003-T) and PRRT_kwDOVWDC_s6xryBc (AtomicWrite symlink-destination refusal and POSIX parent-directory fsync in Unit 4 / 217.004-T)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-02.md"
  - "updated to revision 3 addressing PR #51 Round-2 Copilot review findings PRRT_kwDOVWDC_s6xsUaX (OS-released kernel file lock on .review.lock via flock on Unix / exclusive CreateFile with FILE_FLAG_DELETE_ON_CLOSE on Windows and deterministic two-reclaimer regression test in Unit 3 / 217.003-T) and PRRT_kwDOVWDC_s6xsUbJ (ErrAtomicWriteParentSync committed-but-not-durable contract, recorder rollback/recovery bookkeeping in reviewrecord.go, injected post-rename sync failure tests, and 217.003-T -> 217.004-T blocks dependency in Unit 4 / 217.004-T)"
  - "review attempt 3: PASS (plan revision 3) -\u003e docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-03.md"
  - "updated to revision 4 addressing PR #51 Round-3 Copilot review findings PRRT_kwDOVWDC_s6xs1P- (parent-only containment resolution for .review.lock, symlink/reparse/non-regular lock leaf rejection before and during no-follow open, and symlinked lock-leaf regression test in Unit 3 / 217.003-T) and PRRT_kwDOVWDC_s6xs1Qr (mandatory syncParentDir before clearing .review-pending.json even in RecoverReviewRecording's matching-hash branch and multi-retry durability regression test in Unit 4 / 217.004-T)"
  - "review attempt 4: PASS (plan revision 4) -\u003e docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-04.md"
  - "updated to revision 5 addressing PR #51 Round-4 Copilot review findings PRRT_kwDOVWDC_s6xtZot (canonical manifest identity resolution in acquireManifestLock while preserving no-follow handling of the .review.lock leaf and alias-versus-target contention regression test in Unit 3 / 217.003-T) and PRRT_kwDOVWDC_s6xtZpN (mandatory intent-parent directory sync in createExclusive before any artifact mutation and distinct-directory intent-parent sync regression test in Unit 4 / 217.004-T)"
  - "review attempt 5: PASS (plan revision 5) -\u003e docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-05.md"
  - "updated to revision 6 addressing PR #51 Round-5 Copilot review findings PRRT_kwDOVWDC_s6xt4T1 (assigning cmd.Dir = resolvedDir to the validated canonical absolute directory in ExecFixedArgv and adding a relative-Dir outside-WorkspaceRoot cwd regression test in Unit 4 / 217.004-T) and PRRT_kwDOVWDC_s6xt4Um (syncing rollback-mutated parent directories after os.Remove in rollback and RecoverReviewRecording roll-back branch before clearing .review-pending.json and adding a distinct-directory rollback durability regression test in Unit 4 / 217.004-T)"
  - "review attempt 6: PASS (plan revision 6) -\u003e docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-06.md"
---

# Implementation Plan: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants (`224-S` / `217-F`)

## Problem Frame

Seven P-021 C2 `DEFERRED SCOPE EXPANSION` stash entries (`9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `A602872A`, `730C7684`, `02D81D6E`) were deliberated in `docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md`:

1. **`9152666E` (`medium`, `task`, deferred from `223-S` / `216.001-T`, PR #48)**: `Bundle.ReadFile` in `internal/bundle/bundle.go` reads ZIP archive entries via an unbounded `io.ReadAll(rc)`, while `internal/harnessread/reader.go` (`readHomeZip`) opens `zip.OpenReader` directly instead of routing through a bounded streaming API on `internal/bundle`. Adding `Bundle.OpenFile` and `Bundle.ReadFileBounded` to `internal/bundle` and wiring `internal/harnessread` to use it ensures all callers enforce per-file and remaining-total byte limits before buffering a ZIP entry into memory.
2. **`F7ECBA29` (`low`, `task`, deferred from `223-S` / `216.004-T`, PR #49)**: `loadHoldItems` in `internal/gates/holds.go` silently skips `.md` queue files with missing or unparseable YAML frontmatter or missing `id`, `EvaluateWorkspaceHolds` returns an empty hold map (`holds, nil`) when `backlogroot.Resolve` returns an error or empty root, and `LoadShipmentCoverage` swallows both root-resolution and queue-item scan errors. We must make `loadHoldItems`, `EvaluateWorkspaceHolds`, and `LoadShipmentCoverageChecked` fail closed on unreadable/unparseable queue items and unresolved backlog roots (surfacing `STASH_HOLD_SCAN_UNAVAILABLE`, which `--force` never overrides), while preserving audited operator-only `--force` behavior on `SHIPMENT_ON_HOLD`.
3. **`E1A8A538` (`medium`, `task`, deferred from `223-S` / `216.002-T`, PR #49) + `610CBAA9` (`medium`, `task`, deferred from `223-S` / `216.002-T`, PR #49)**: `RecordReviewResult` in `internal/ops/reviewrecord.go` runs `prepareRecording` (validating `attempt`, artifact absence, and manifest state) *before* creating the exclusive `.review-pending.json` marker, allowing concurrent writers to pass `prepareRecording` on a stale snapshot and overwrite an immutable artifact/manifest once the first writer finishes. Meanwhile, `RecoverReviewRecording` does not coordinate with an active recorder, so invoking `review_recover-recording` while `RecordReviewResult` is between `recordStepIntent` and `recordStepManifest` can delete an in-flight artifact and `.review-pending.json` marker. Both must coordinate via a per-manifest **OS-released kernel file lock** on `<canonical manifest dir>/.<canonical manifest base>.review.lock` (deriving the lock path from the canonical manifest identity `manifestAbs, mRel, err := containedRel(realRoot, root, manifestRel)` so any in-workspace symlink alias `alias.md -> manifest.md` and `manifest.md` contend on the exact same canonical `.manifest.md.review.lock`, while never passing `lockAbs` itself through `containedRel` / `ResolveContainedPath` / `EvalSymlinks` and rejecting symlink/reparse/non-regular lock leaves via `os.Lstat` and no-follow open: `os.OpenFile(..., os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)` + `syscall.Flock(LOCK_EX|LOCK_NB)` with `os.SameFile` inode-identity verification in `internal/ops/reviewlock_unix.go` on Unix; `syscall.CreateFile` with `shareMode = 0` and `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` plus `GetFileInformationByHandle` reparse/directory rejection in `internal/ops/reviewlock_windows.go` on Windows) acquired before `prepareRecording` and before recovery inspection. Because the OS kernel serializes lock acquisition and automatically releases the lock handle when an owning process crashes or is killed (`SIGKILL` / `TerminateProcess`), concurrent reclaimers never race on user-space read-then-unlink and at most one holder can ever acquire the lock.
4. **`02D81D6E` (`low`, `task`, deferred from `185-S` / `179-F`, PR #37)**: Harden `internal/ops/exec.go`, `internal/ops/atomicwrite.go`, `internal/ops/reviewrecord.go`, and `internal/ops/containment.go` beyond the initial `179-F` contract: (a) cap `ExecFixedArgv` stdout/stderr buffers (`DefaultMaxExecOutputBytes = 16 << 20`, returning `ErrExecOutputTooLarge` on overflow); (b) reject current-directory / relative `PATH` hijacks (`exec.ErrDot` or non-absolute `LookPath` result) when resolving allowlisted bare executable names in `ExecFixedArgv`; (c) validate `ExecSpec.Dir` when non-empty (requiring an existing canonical directory with no post-symlink `..` traversal, verifying `resolvedDir, err := ResolveContainedPath(spec.WorkspaceRoot, spec.Dir)` when `spec.WorkspaceRoot != ""`, and assigning `cmd.Dir = resolvedDir` so `os/exec` executes inside the validated canonical absolute directory rather than resolving a relative `spec.Dir` against the caller's `cwd`); (d) harden `AtomicWriteFunc` / `AtomicWriteFile` in `internal/ops/atomicwrite.go` with symlink-destination (and non-regular destination) refusal via `os.Lstat` before writing/renaming over `targetPath`, parent-directory `fsync` (`dir.Sync()` on `filepath.Dir(targetPath)`) after `os.Rename` on POSIX (`runtime.GOOS != "windows"`) returning a typed committed-but-not-durable error wrapping `ErrAtomicWriteParentSync` when the rename succeeded on disk but `syncParentDir` failed, and corresponding recorder durability, rollback, and recovery bookkeeping in `internal/ops/reviewrecord.go` (`createExclusive` calling `syncParentDir(filepath.Dir(p.intentAbs))` after `f.Sync()`/`f.Close()` before `wrote.intent = true` and before any artifact mutation, removing `p.intentAbs` and returning an error wrapping `ErrAtomicWriteParentSync` on failure; `wrote.artifact` / `wrote.manifest` / `wrote.plan` marked true on `ErrAtomicWriteParentSync` before `rollback`; `rollback` calling `syncParentDir` immediately after `os.Remove(p.manifestAbs)` when `p.manifestOld == nil` and after `os.Remove(p.artifactAbs)` and appending any sync error to `rerrs` so `p.intentAbs` is retained on any rollback directory-sync failure; and `RecoverReviewRecording` requiring a successful `syncParentDir` both in the roll-forward branch even when `sha256Hex(plan) == sha256Hex(in.PlanNew)` and in the roll-back branch on `filepath.Dir(artifactAbs)` and `filepath.Dir(manifestAbs)` even if `artifactAbs` was already unlinked on an earlier attempt before removing `.review-pending.json`); and (e) reject Windows Alternate Data Streams (`:` in any path component) and Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM0`..`COM9`, `LPT0`..`LPT9`, including superscript digits, with or without extensions, case-insensitively) across all platforms in `ResolveContainedPath`.
5. **`A602872A` (`medium`, `task`, deferred from `223-S` / `216.005-T`, PR #49) + `730C7684` (`low`, `task`, deferred from `180-S` / `172.009-T`, PR #43)**: Grant `gsd/review_record-result` and `gsd/review_recover-recording` to the Stage agent's `tools:` frontmatter list in `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md`, narrow the Orchestrator agent's backlogit tool wildcard (`'backlogit/*'` / `{{BACKLOG_TOOLS}}`) in `templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` to `{{BACKLOG_TOOLS_GUARDED}}` / `checkpoint.BacklogitTools`, and refresh `.gsd/harness-manifest.yaml` checksums in one atomic commit.

## Requirements Trace

| Requirement | Source Stash / Deliberation | Target Unit |
|---|---|---|
| R1. Add `Bundle.OpenFile` and `Bundle.ReadFileBounded` (plus `DefaultMaxBundleFileBytes` and `ErrEntryTooLarge`) to `internal/bundle/bundle.go`, wire `internal/harnessread/reader.go` (`readHomeZip`) to stream through `bundle.Open` / `Bundle.OpenFile` with per-file and remaining-total byte limits enforced before buffering, and add oversized-ZIP-entry regression tests | `9152666E` | Unit 1 (`217.001-T`) |
| R2. Make `loadHoldItems`, `EvaluateWorkspaceHolds`, and `LoadShipmentCoverageChecked` (`internal/gates/holds.go` and `internal/cli/cli.go`) fail closed on unreadable/unparseable queue items and unresolved/conflicting backlog roots, and verify `--force` never overrides `STASH_HOLD_SCAN_UNAVAILABLE` while preserving audited operator `--force` on `SHIPMENT_ON_HOLD` | `F7ECBA29` | Unit 2 (`217.002-T`) |
| R3. Acquire a per-manifest OS-released kernel file lock on `<canonical manifest dir>/.<canonical manifest base>.review.lock` (deriving the lock path from the canonical manifest identity `manifestAbs, mRel, err := containedRel(realRoot, root, manifestRel)` so any in-workspace symlink alias `alias.md -> manifest.md` and `manifest.md` contend on the exact same canonical `.manifest.md.review.lock`, while never passing `lockAbs` itself through `containedRel` / `ResolveContainedPath` / `EvalSymlinks` and rejecting symlink/reparse/non-regular lock leaves via `os.Lstat` and no-follow open: `syscall.O_NOFOLLOW` + `syscall.Flock(LOCK_EX\|LOCK_NB)` with `os.SameFile` inode-identity check in `internal/ops/reviewlock_unix.go`; `syscall.CreateFile` with `shareMode = 0` and `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` plus `GetFileInformationByHandle` reparse/directory check in `internal/ops/reviewlock_windows.go`) in `RecordReviewResult` before `prepareRecording` and in `RecoverReviewRecording` before inspecting `.review-pending.json` (`internal/ops/reviewrecord.go`, `internal/ops/reviewops.go`) so active concurrent recorders and recovery runs (including via symlink aliases) fail closed with `ErrRecordingActive` (`RECORDING_ACTIVE`), symlinked lock leaves are rejected without touching the symlink target, kernel-released locks after abrupt process crashes are reclaimed without user-space unlink races, and two concurrent reclaimers racing after a crash allow at most one lock holder | `E1A8A538`, `610CBAA9` | Unit 3 (`217.003-T`) |
| R4. Harden `internal/ops/exec.go` (cap stdout/stderr buffers with `ErrExecOutputTooLarge`, reject relative/`ErrDot` `LookPath` resolutions for bare executables, validate `ExecSpec.Dir` and assign `cmd.Dir = resolvedDir` to the validated canonical absolute directory), `internal/ops/atomicwrite.go` (refuse symlink/non-regular destinations via `os.Lstat` before rename and perform parent-directory `fsync` after rename on POSIX returning `ErrAtomicWriteParentSync` on post-rename sync failure), `internal/ops/reviewrecord.go` (sync `filepath.Dir(p.intentAbs)` via `syncParentDir` in `createExclusive` before `wrote.intent = true` and before any artifact mutation, removing `p.intentAbs` and stopping on failure; mark `wrote.artifact`/`wrote.manifest`/`wrote.plan` true on `ErrAtomicWriteParentSync` before `rollback`; call `syncParentDir` after `os.Remove(p.manifestAbs)` when `p.manifestOld == nil` and after `os.Remove(p.artifactAbs)` in `rollback`, appending any sync error to `rerrs` before clearing `p.intentAbs`; require a successful `syncParentDir` in `RecoverReviewRecording` both on the roll-forward branch even when `sha256Hex(plan) == sha256Hex(in.PlanNew)` and on the roll-back branch on `filepath.Dir(artifactAbs)` and `filepath.Dir(manifestAbs)` even when `artifactAbs` was already unlinked before clearing `.review-pending.json`; and retain the pending marker whenever rollback or recovery sync fails), and `internal/ops/containment.go` (reject Windows ADS `:` and reserved device names across all OSes in `ResolveContainedPath`) | `02D81D6E` | Unit 4 (`217.004-T`) |
| R5. Atomically update `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md` (grant `gsd/review_record-result` and `gsd/review_recover-recording`), `templates/agents/_orchestrator.agent.md.tmpl` + `.github/agents/_orchestrator.agent.md` (narrow `'backlogit/*'` / `{{BACKLOG_TOOLS}}` to `{{BACKLOG_TOOLS_GUARDED}}` / `checkpoint.BacklogitTools`), and `.gsd/harness-manifest.yaml` checksums | `A602872A`, `730C7684` | Unit 5 (`217.005-T`) |

## Implementation Units

### Unit 1 (`217.001-T`): `9152666E` — Bounded Streaming Reader API in `internal/bundle` & `internal/harnessread`

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first` (write failing oversized-ZIP-entry tests in `internal/bundle/bundle_test.go` and `internal/harnesssurfaces/surfaces_test.go` before modifying `bundle.go` and `reader.go`)
* **Files Affected**:
  * `internal/bundle/bundle.go`
  * `internal/bundle/bundle_test.go`
  * `internal/harnessread/reader.go`
  * `internal/harnesssurfaces/surfaces_test.go`
* **Changes Required**:
  1. **`internal/bundle/bundle.go`**:
     - Define `DefaultMaxBundleFileBytes int64 = 16 << 20` (16 MiB) and `ErrEntryTooLarge = errors.New("bundle entry exceeds size limit")`.
     - Add `func (b *Bundle) OpenFile(relPath string) (io.ReadCloser, int64, error)`:
       - Normalizes `relPath` with `normalizeRel(relPath)` (rejecting empty/invalid paths).
       - In ZIP mode (`b.isZip`): looks up `zf, ok := b.zipEntries[norm]`; returns `&os.PathError{Op: "open", Path: norm, Err: os.ErrNotExist}` when absent; returns `&os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}` when `!zf.Mode().IsRegular()`; rejects `zf.UncompressedSize64 > math.MaxInt64` with `ErrEntryTooLarge`; opens `rc, err := zf.Open()`; and returns `rc, int64(zf.UncompressedSize64), nil`.
       - In directory mode (`!b.isZip`): opens `f, err := os.Open(filepath.Join(b.sourcePath, filepath.FromSlash(norm)))`, stats `info, err := f.Stat()`, closes `f` and returns `&os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}` if `!info.Mode().IsRegular()`, and returns `f, info.Size(), nil`.
     - Add `func (b *Bundle) ReadFileBounded(relPath string, maxBytes int64) ([]byte, error)`:
       - Rejects `maxBytes < 0` with `fmt.Errorf("invalid bundle maxBytes %d", maxBytes)`.
       - Calls `rc, declared, err := b.OpenFile(relPath)` (closing `rc` via `defer`).
       - Checks `declared > maxBytes` *before* allocating or reading, returning `fmt.Errorf("%w: %s (%d > %d)", ErrEntryTooLarge, relPath, declared, maxBytes)`.
       - Computes `limit := maxBytes + 1` (saturated at `math.MaxInt64` when `maxBytes == math.MaxInt64`), reads `data, err := io.ReadAll(io.LimitReader(rc, limit))`, and if `int64(len(data)) > maxBytes`, returns `fmt.Errorf("%w: %s (> %d)", ErrEntryTooLarge, relPath, maxBytes)`.
     - Update `func (b *Bundle) ReadFile(relPath string) ([]byte, error)` to delegate to `b.ReadFileBounded(relPath, DefaultMaxBundleFileBytes)`.
  2. **`internal/harnessread/reader.go`**:
     - Update `readHomeZip` to open `r.homeZip` via `bundle.Open(r.homeZip)` (deferring `b.Close()`) and call `rc, declared, err := b.OpenFile(want)` instead of duplicating `zip.OpenReader` loops:
       - Maps `errors.Is(err, os.ErrNotExist)` to `failureResult(ErrPathNotFound, displayPath)`, `errors.Is(err, os.ErrInvalid)` to `failureResult(ErrNotRegularFile, displayPath)`, `errors.Is(err, bundle.ErrEntryTooLarge)` to `failureResult(ErrFileSizeLimit, displayPath)`, and any other open error to `failureResult(ErrIO, displayPath)`.
       - Enforces `declared > int64(limits.MaxFileBytes)` (`ErrFileSizeLimit`) and `declared > int64(remaining)` (`ErrTotalSizeLimit`) before reading, charges `r.bytesReserved += int(declared)`, reads from `io.LimitReader(rc, int64(bound)+1)`, charges any excess `len(data) - int(declared)` if the stream produced more bytes than declared, and returns `ErrFileSizeLimit` / `ErrTotalSizeLimit` if `len(data)` exceeds `limits.MaxFileBytes` or `remaining`.
  3. **Unit Tests (`internal/bundle/bundle_test.go`, `internal/harnesssurfaces/surfaces_test.go`)**:
     - Test `Bundle.ReadFileBounded` and `Bundle.OpenFile` on a ZIP archive containing an entry whose size exceeds `maxBytes`, verifying `errors.Is(err, ErrEntryTooLarge)`.
     - Test `ResolveShipment` in `internal/harnesssurfaces/surfaces_test.go` against a `gsd-assets.zip` bundle whose surface template entry exceeds `MaxFileBytes` (returning `UNRESOLVED` / `FILE_SIZE_LIMIT`) or `MaxTotalBytes` (returning `UNRESOLVED` / `TOTAL_SIZE_LIMIT`).
* **Verification**:
  * `go test -v ./internal/bundle/... ./internal/harnessread/... ./internal/harnesssurfaces/...`

### Unit 2 (`217.002-T`): `F7ECBA29` — Fail-Closed Queue-Item & Backlog-Root Hold Scanning in `internal/gates/holds.go`

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/gates/holds.go`
  * `internal/gates/holds_test.go`
  * `internal/cli/cli.go`
  * `internal/cli/topology_branch_test.go`
* **Changes Required**:
  1. **`internal/gates/holds.go`**:
     - In `loadHoldItems(queueDir string) (map[string]*holdItem, error)`:
       - Inspect `queueDir` with `qInfo, err := os.Lstat(queueDir)`: if `os.IsNotExist(err)`, return `map[string]*holdItem{}, nil`; if `err != nil`, return `nil, err`; if `qInfo.Mode()&os.ModeSymlink != 0 || !qInfo.IsDir()`, return `nil, fmt.Errorf("queue directory %s is not a regular directory", queueDir)`.
       - In the `os.ReadDir(queueDir)` loop: if `e.Type()&os.ModeSymlink != 0`, return `nil, fmt.Errorf("queue entry %s is a symlink", e.Name())`.
       - For every `.md` regular file in `queueDir`:
         - If `m := frontmatterRegex.FindSubmatchIndex(raw); m == nil`, return `nil, fmt.Errorf("queue entry %s: missing YAML frontmatter", e.Name())` instead of `continue`.
         - If `err := yaml.Unmarshal(raw[m[2]:m[3]], &fm); err != nil || fm == nil`, return `nil, fmt.Errorf("queue entry %s: malformed YAML frontmatter", e.Name())` instead of `continue`.
         - If `fm["id"] == nil || strings.TrimSpace(fmt.Sprint(fm["id"])) == ""`, return `nil, fmt.Errorf("queue entry %s: missing id in frontmatter", e.Name())` instead of `continue`.
     - In `EvaluateWorkspaceHolds(workspace string) (map[string][]HoldRecord, error)`:
       - When `root, rerr := backlogroot.Resolve(workspace, nil)` returns `rerr != nil`, return `nil, fmt.Errorf("hold scan: %w", rerr)`.
       - When `root == ""`, return `nil, errors.New("hold scan: backlog storage root not found")`.
     - Add `LoadShipmentCoverageChecked(workspace string) (map[string][]string, error)`:
       - Returns an error when `backlogroot.Resolve(workspace, nil)` fails or returns `root == ""`, or when `loadHoldItems(filepath.Join(root, "queue"))` fails.
       - Update `LoadShipmentCoverage(workspace string) map[string][]string` to call `LoadShipmentCoverageChecked(workspace)` and return an empty map on error for backwards compatibility with existing callers.
  2. **`internal/cli/cli.go`**:
     - In `runGateDAGReadiness`: call `cov, cerr := gates.LoadShipmentCoverageChecked(workspace)` after `EvaluateWorkspaceHolds(workspace)` and return the `status: "degraded"` payload if `cerr != nil`.
     - In `runGatePipelineTopology`: preserve and verify that any error from `EvaluateWorkspaceHolds(workspace)` (including queue-item YAML parse errors and unresolved/conflicting backlog-root errors) sets `holdUnavailable = true` and emits `STASH_HOLD_SCAN_UNAVAILABLE`, which `--force` cannot override.
  3. **Unit & CLI Tests (`internal/gates/holds_test.go`, `internal/cli/topology_branch_test.go`)**:
     - Test in `internal/gates/holds_test.go` that `EvaluateWorkspaceHolds` and `LoadShipmentCoverageChecked` fail closed on: (a) a queue `.md` file without frontmatter, (b) a queue `.md` file with invalid YAML frontmatter, (c) a queue `.md` file missing `id`, (d) a workspace with no `.backlog`/`.backlogit` directory, and (e) a workspace with both `.backlog` and `.backlogit` present (dual-root conflict).
     - Test in `internal/cli/topology_branch_test.go` that `gsd gate pipeline-topology --phase pre_claim --force` fails closed with `status: "block"`, `exit_code: 1`, `token: "STASH_HOLD_SCAN_UNAVAILABLE"` when a queue `.md` item has malformed YAML frontmatter or when the backlog root is missing/conflicting.
* **Verification**:
  * `go test -v ./internal/gates/... ./internal/cli/...`

### Unit 3 (`217.003-T`): `E1A8A538` & `610CBAA9` — Per-Manifest Exclusive Locking & Recorder/Recovery Liveness Coordination in `internal/ops/reviewrecord.go`

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/ops/reviewrecord.go`
  * `internal/ops/reviewlock_unix.go`
  * `internal/ops/reviewlock_windows.go`
  * `internal/ops/reviewops.go`
  * `internal/ops/reviewrecord_test.go`
* **Changes Required**:
  1. **`internal/ops/reviewrecord.go`, `internal/ops/reviewlock_unix.go` (`//go:build !windows`), and `internal/ops/reviewlock_windows.go` (`//go:build windows`)**:
     - Define `ErrRecordingActive = errors.New("a review recording is currently active for this manifest")`.
     - Add `manifestLockRel(manifestRel string) string` returning `path.Join(path.Dir(manifestRel), "."+path.Base(manifestRel)+".review.lock")`.
     - Implement an **OS-released kernel file lock** in `acquireManifestLock(root, manifestPath string) (release func(), err error)` in `internal/ops/reviewrecord.go` calling platform-specific `acquireOSLockFile(lockAbs string) (release func(), err error)`:
       - **Canonical manifest identity resolution + lock-leaf no-follow (do NOT dereference the `.review.lock` leaf)**: First resolve `absRoot` and `realRoot` (`filepath.EvalSymlinks`) and resolve the **canonical manifest identity** via `manifestAbs, mRel, err := containedRel(realRoot, root, manifestPath)` (where `containedRel` / `ResolveContainedPath` resolves any in-workspace symlink alias `alias.md -> manifest.md` to the canonical `manifestAbs` and `mRel`, so any caller passing `alias.md` and any caller passing `manifest.md` derive the exact same canonical `lockAbs` (`.manifest.md.review.lock`) and canonical `intentAbs` (`.manifest.md.review-pending.json`) and contend on the same lock). Ensure the canonical parent directory `parentDirAbs := filepath.Dir(manifestAbs)` (`path.Dir(mRel)`) exists (`os.MkdirAll(parentDirAbs, 0o755)` and re-verify containment on `parentDirAbs` via `containedRel(realRoot, root, path.Dir(mRel))`), and then construct `lockAbs := filepath.Join(parentDirAbs, "."+filepath.Base(manifestAbs)+".review.lock")` directly from the canonical manifest directory and canonical manifest basename **without ever passing `lockAbs` (or `manifestLockRel(mRel)`) through `containedRel` / `ResolveContainedPath` / `EvalSymlinks`** (which would dereference a symlink at `.<manifest>.review.lock` to its in-workspace target file, causing a subsequent `os.Lstat(lockAbs)`, metadata write, or Unix release `os.Remove(lockAbs)` to inspect, truncate, or delete that target file).
       - **Reject symlink, reparse point, or non-regular lock leaf before and during open without following links**:
         - Check `info, err := os.Lstat(lockAbs)` before opening: if `err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular())`, refuse immediately with `ErrPathEscape` without opening, truncating, writing, or deleting `lockAbs`.
       - **Unix (`internal/ops/reviewlock_unix.go`, `//go:build !windows`)**:
         - In a bounded loop, inspect `os.Lstat(lockAbs)` (refusing symlinks or non-regular files with `ErrPathEscape`), open `lockAbs` without following symlinks at the leaf via `os.OpenFile(lockAbs, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)` (returning `ErrPathEscape` on `syscall.ELOOP`/`syscall.EMLINK` or non-regular `f.Stat()` and closing `f` without modifying or removing `lockAbs`), and acquire a non-blocking exclusive kernel flock via `syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)`: if `Flock` returns `syscall.EWOULDBLOCK` or `syscall.EAGAIN`, close `f` and return `ErrRecordingActive`.
         - After `Flock` succeeds, verify inode identity via `f.Stat()` vs `os.Lstat(lockAbs)` (`os.SameFile(fdStat, pathStat)` and `pathStat.Mode()&os.ModeSymlink == 0 && pathStat.Mode().IsRegular()`), retrying in a bounded loop if a prior holder unlinked the old inode before closing so all holders synchronize on the exact regular-file inode currently linked at `lockAbs`.
         - Write diagnostic owner metadata (`{"pid": <os.Getpid()>, "started_at": "<RFC3339Nano UTC>", "token": "<random-hex>"}`) to `f` while holding `LOCK_EX`.
         - On normal release, `os.Remove(lockAbs)` runs **while still holding `LOCK_EX`**, followed by `syscall.Flock(int(f.Fd()), syscall.LOCK_UN)` and `f.Close()`.
         - If a process crashes or is killed (`SIGKILL`), the kernel closes `f` and releases `LOCK_EX` automatically; when two reclaimers subsequently race on the surviving file, both open the same inode and the kernel grants `LOCK_EX` to **exactly one** reclaimer while the second immediately receives `EWOULDBLOCK` -> `ErrRecordingActive` (zero unlink race).
       - **Windows (`internal/ops/reviewlock_windows.go`, `//go:build windows`)**:
         - Inspect `os.Lstat(lockAbs)` before opening (refusing symlinks, reparse points, or non-regular files with `ErrPathEscape`).
         - Open `lockAbs` via `syscall.CreateFile` with `syscall.GENERIC_READ|syscall.GENERIC_WRITE`, `shareMode = 0` (exclusive — no read, write, or delete sharing), `syscall.OPEN_ALWAYS`, and `syscall.FILE_ATTRIBUTE_NORMAL | 0x00200000` (`FILE_FLAG_OPEN_REPARSE_POINT`, **without** `FILE_FLAG_DELETE_ON_CLOSE` so opening a reparse point or symlink never deletes the link or its target on close).
         - Immediately inspect the open handle via `syscall.GetFileInformationByHandle(h, &bhfi)`: if `bhfi.FileAttributes&0x0400 != 0` (`FILE_ATTRIBUTE_REPARSE_POINT`) or `bhfi.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0`, close `h` immediately and return `ErrPathEscape` without truncating, writing, or deleting `lockAbs`.
         - When held by any live process, concurrent callers receive `ERROR_SHARING_VIOLATION` (`syscall.Errno(32)`) -> `ErrRecordingActive`.
         - Write diagnostic owner metadata (`pid`, `started_at`, `token`) to the verified regular-file handle; on normal release, close the handle and remove `lockAbs` (after verifying `os.Lstat(lockAbs)` is a regular non-reparse file).
         - If the owning process crashes or is killed via `TerminateProcess`, the Windows kernel automatically closes the exclusive handle; and if two reclaimers subsequently race on the surviving unheld regular `.review.lock` file, both call `CreateFile` with `OPEN_ALWAYS` and `shareMode = 0` without unlinking first, and the NT kernel grants the exclusive handle to **exactly one** reclaimer while the second receives `ERROR_SHARING_VIOLATION` -> `ErrRecordingActive`.
     - In `recordReviewResult(root string, r ReviewResult, hook func(step string) error) error`:
       - Validate `r.ManifestPath` and call `release, err := acquireManifestLock(root, r.ManifestPath)` **before** calling `prepareRecording(root, r)`.
       - Defer `release()` so the per-manifest lock is held continuously from before `prepareRecording` through `recordStepFinish` or rollback.
     - In `RecoverReviewRecording(root, manifestRel string) (RecoveryOutcome, error)`:
       - Acquire `release, err := acquireManifestLock(root, manifestRel)` (and `defer release()`) **before** inspecting `intentAbs` (`.review-pending.json`). While a live `RecordReviewResult` process holds the per-manifest lock, `RecoverReviewRecording` immediately returns `"", ErrRecordingActive` without removing `.review-pending.json` or the in-flight artifact; if the prior recorder crashed abruptly, the OS has already released `<manifest>.review.lock` so `acquireManifestLock` acquires it exclusively and recovers `.review-pending.json`.
  2. **`internal/ops/reviewops.go`**:
     - In `reviewErrorResult(err error)`, map `case errors.Is(err, ErrRecordingActive): code = "RECORDING_ACTIVE"`.
  3. **Unit Tests (`internal/ops/reviewrecord_test.go`)**:
     - Keep the `errSimulatedCrash` test for mid-write rollback/roll-forward verification.
     - Active-holder contention test: two concurrent `RecordReviewResult` calls on the same manifest serialize/reject via `acquireManifestLock` (`ErrRecordingActive`) before `prepareRecording` so neither can validate against a stale snapshot and overwrite the other's artifact or manifest, and calling `RecoverReviewRecording` while `recordReviewResult` is paused inside its `hook` at `recordStepArtifact` or `recordStepManifest` returns `ErrRecordingActive`, leaves `.review-pending.json` and the in-flight artifact untouched, and allows the paused `recordReviewResult` to complete cleanly when resumed.
     - **Alias-versus-target manifest contention regression test**: create an in-workspace symlink alias `alias.md -> manifest.md` to the review manifest and prove that while `RecordReviewResult` holds the lock via `manifest.md` (or `alias.md`), a concurrent `RecoverReviewRecording` or `RecordReviewResult` invoked via `alias.md` (or `manifest.md`) observes the exact same canonical `.manifest.md.review.lock` and returns `ErrRecordingActive` without deleting the active writer's `.review-pending.json` or in-flight artifact.
     - **Killed-subprocess (`cmd.Process.Kill()`) crash-recovery regression test**: spawn a child test subprocess that acquires `<manifest>.review.lock`, writes `.review-pending.json` (`RECORDING_PENDING`), signals readiness, and is terminated via `cmd.Process.Kill()` without running `defer release()`, proving the OS kernel releases `<manifest>.review.lock` on abrupt termination and `RecoverReviewRecording` (followed by a subsequent `RecordReviewResult`) succeeds.
     - **Deterministic two-reclaimer regression test**: after an abrupt crash leaves `.review-pending.json` (and any unremoved `<manifest>.review.lock` inode) on disk, release two concurrent reclaimers (`RecoverReviewRecording` / `RecordReviewResult`) simultaneously at a synchronization barrier while holding the winning reclaimer inside the lock window, and verify that **at most one** acquires `<manifest>.review.lock` while the other receives `ErrRecordingActive` (never two live lock holders).
     - **Symlinked lock-leaf regression test**: pre-create `<manifest dir>/.<manifest>.review.lock` as a symlink pointing to an existing in-workspace file with known content, run both `RecordReviewResult` and `RecoverReviewRecording`, and verify that both reject the lock path (`errors.Is(err, ErrPathEscape)`) and that the symlink target file's contents and existence remain 100% untouched (neither truncated by lock metadata nor deleted on release).
* **Verification**:
  * `go test -v ./internal/ops/...`

### Unit 4 (`217.004-T`): `02D81D6E` — Harden `internal/ops` Execution, AtomicWrite, and Path Containment Primitives (`internal/ops/exec.go`, `internal/ops/atomicwrite.go`, `internal/ops/reviewrecord.go`, and `internal/ops/containment.go`)

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Dependencies**: `217.003-T` (`blocks`, so Unit 3 and Unit 4 do not conflict on `internal/ops/reviewrecord.go`)
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/ops/exec.go`
  * `internal/ops/exec_test.go`
  * `internal/ops/atomicwrite.go`
  * `internal/ops/atomicwrite_test.go`
  * `internal/ops/reviewrecord.go`
  * `internal/ops/reviewrecord_test.go`
  * `internal/ops/containment.go`
  * `internal/ops/containment_test.go`
* **Changes Required**:
  1. **`internal/ops/exec.go`**:
     - Define `DefaultMaxExecOutputBytes int64 = 16 << 20` (16 MiB) and `ErrExecOutputTooLarge = errors.New("exec output exceeds limit")`.
     - Add optional fields `MaxOutputBytes int64` and `WorkspaceRoot string` to `ExecSpec`.
     - Implement a `boundedBuffer` writer capping buffered bytes at `limit` (defaulting to `DefaultMaxExecOutputBytes` when `spec.MaxOutputBytes <= 0`); if either `stdout` or `stderr` exceeds `limit`, `ExecFixedArgv` returns `fmt.Errorf("%w: limit %d bytes", ErrExecOutputTooLarge, limit)`.
     - Validate `spec.Dir` when non-empty and assign `cmd.Dir = resolvedDir`:
       - Reject any `..` segment after a symlink in `spec.Dir` (`validateWorkingDir(spec.Dir, spec.WorkspaceRoot)`), resolve the canonical absolute directory `resolvedDir` (`resolvedDir, err := ResolveContainedPath(spec.WorkspaceRoot, spec.Dir)` when `spec.WorkspaceRoot != ""` so a relative `spec.Dir` is resolved and contained against `spec.WorkspaceRoot`, or `filepath.Abs` + `filepath.EvalSymlinks` when `spec.WorkspaceRoot == ""`), and verify via `os.Stat(resolvedDir)` that `resolvedDir` exists and is a directory.
       - After validation succeeds, `ExecFixedArgv` MUST assign `cmd.Dir = resolvedDir` (and pass `resolvedDir` to `rejectScriptExecutable`) — the validated canonical absolute directory, never the raw `spec.Dir` (which `os/exec` would otherwise resolve relative to the caller process's current working directory `cwd`, allowing `cwd` outside `spec.WorkspaceRoot` with a relative `spec.Dir: "child"` to execute in `<cwd>/child` outside `WorkspaceRoot`).
     - Harden bare executable resolution in `ExecFixedArgv` / `rejectScriptExecutable`:
       - When `exe` contains no path separator (`/` or `\`), resolve `p, err := exec.LookPath(exe)`. If `errors.Is(err, exec.ErrDot)` or (when `err == nil`) `!filepath.IsAbs(p)`, reject with `fmt.Errorf("%w: relative PATH resolution for %q", ErrExecNotAllowed, exe)`. When `err == nil`, use the resolved absolute path `p` for both `rejectScriptExecutable` and `exec.CommandContext(ctx, execPath, spec.Argv[1:]...)` so `cmd.Dir` can never redirect a bare executable name to a binary inside `spec.Dir`.
  2. **`internal/ops/atomicwrite.go` and `internal/ops/reviewrecord.go`**:
     - **Symlink-destination refusal in `AtomicWrite` (`AtomicWriteFunc` / `AtomicWriteFile`)**: Before writing/renaming the temp file over `targetPath` (`path`), inspect `os.Lstat(resolvedTarget)`; if `err == nil` and `info.Mode()&os.ModeSymlink != 0` (or `!info.Mode().IsRegular()`), refuse with a clear error before `os.Rename` so `AtomicWrite` never overwrites or traverses a symlink (or non-regular) destination.
     - **Parent-directory `fsync` after `AtomicWrite` rename on POSIX & `ErrAtomicWriteParentSync` contract**: Define `ErrAtomicWriteParentSync = errors.New("atomic write committed rename but parent directory sync failed")`. After `os.Rename(tmpPath, resolvedTarget)` succeeds (`done = true`), call an injectable `syncParentDir(filepath.Dir(resolvedTarget))` helper (which on `runtime.GOOS != "windows"` opens `filepath.Dir(resolvedTarget)` read-only and calls `dir.Sync()`, closing the handle afterward and tolerating `EINVAL`/`ENOTSUP`/`EBADF` where directory `fsync` is unsupported while returning real I/O errors). When `syncParentDir` fails after `os.Rename` succeeded, `AtomicWriteFunc` / `AtomicWriteFile` returns an error wrapping `ErrAtomicWriteParentSync` (`fmt.Errorf("atomic write: sync parent dir: %w: %w", ErrAtomicWriteParentSync, err)`).
     - **Recorder rollback & recovery bookkeeping in `internal/ops/reviewrecord.go`**:
       - **Intent-parent directory sync before any artifact mutation (`createExclusive`)**: `createExclusive(p.intentAbs, p.intentBytes)` in `internal/ops/reviewrecord.go` MUST also call `syncParentDir(filepath.Dir(p.intentAbs))` immediately after `f.Sync()` and `f.Close()`, **before** `wrote.intent = true` and before any artifact directory creation (`os.MkdirAll(filepath.Dir(p.artifactAbs), 0o755)`) or artifact write in `review-history/` occurs. If `syncParentDir(filepath.Dir(p.intentAbs))` fails during `createExclusive`, `createExclusive` / `recordReviewResult` removes `p.intentAbs` (`_ = os.Remove(p.intentAbs)`) and stops immediately, returning an error wrapping `ErrAtomicWriteParentSync` (`fmt.Errorf("create exclusive: sync parent dir: %w: %w", ErrAtomicWriteParentSync, err)`) without creating or mutating `p.artifactAbs`, `p.manifestAbs`, or `p.planAbs`.
       - **Committed-on-disk tracking & rollback directory-sync durability (`recordReviewResult` & `rollback`)**: In `recordReviewResult`, whenever `AtomicWriteFile` returns `err != nil` for the artifact, manifest, or plan write, check `errors.Is(err, ErrAtomicWriteParentSync)`: if true, the rename already took effect on disk, so set `wrote.artifact = true` (after artifact rename), `wrote.manifest = true` (after manifest rename), or `wrote.plan = true` (after plan rename) **before** calling `rollback(fmt.Errorf(...))`. In `rollback`:
         - When `wrote.manifest` is true and `p.manifestOld == nil` (so `rollback` deletes the newly created manifest via `os.Remove(p.manifestAbs)`), `rollback` MUST also call `syncParentDir(filepath.Dir(p.manifestAbs))` immediately after `os.Remove(p.manifestAbs)` and append any sync error to `rerrs` (when `p.manifestOld != nil`, `AtomicWriteFile(p.manifestAbs, p.manifestOld, 0o644)` already calls `syncParentDir(filepath.Dir(p.manifestAbs))` and appends any `ErrAtomicWriteParentSync` error to `rerrs`).
         - When `wrote.artifact` is true (so `rollback` deletes `p.artifactAbs` via `os.Remove(p.artifactAbs)`), `rollback` MUST also call `syncParentDir(filepath.Dir(p.artifactAbs))` immediately after `os.Remove(p.artifactAbs)` and append any sync error to `rerrs`.
         - Because `rerrs` is checked before removing `p.intentAbs`, any failure to sync a rollback-mutated directory (`filepath.Dir(p.artifactAbs)`, `filepath.Dir(p.manifestAbs)`, or `filepath.Dir(p.planAbs)`) causes `rollback` to retain `p.intentAbs` (`rollback incomplete, intent marker retained`) without clearing the recovery marker. Only when all rollback restores/deletions and their parent-directory syncs succeed does `rollback` remove `p.intentAbs` and call `syncParentDir(filepath.Dir(p.intentAbs))`.
       - **Recovery roll-forward and roll-back directory-sync durability (`RecoverReviewRecording`)**:
         - On the roll-forward branch (`rosterHas(...) == true`), if `sha256Hex(plan) == in.PlanOldSHA256` and `AtomicWriteFile(planAbs, in.PlanNew, perm)` returns an error (including `ErrAtomicWriteParentSync` where `planAbs` was renamed on disk before `syncParentDir` failed), return the error **without** removing `intentAbs` so the pending marker is retained.
         - When `sha256Hex(plan) == sha256Hex(in.PlanNew)` (the matching-hash branch — reached either when `recordReviewResult` crashed after `recordStepPlan` or when a prior `RecoverReviewRecording` call's `AtomicWriteFile(planAbs, in.PlanNew, perm)` renamed `planAbs` on disk before its parent-directory sync failed), `RecoverReviewRecording` MUST NOT skip parent-directory durability and remove `intentAbs`. Instead, before removing `intentAbs` and returning `RecoveryRolledForward`, `RecoverReviewRecording` MUST explicitly invoke `syncParentDir` on `filepath.Dir(planAbs)`, `filepath.Dir(manifestAbs)`, and `filepath.Dir(artifactAbs)`.
         - Likewise on the `RecoverReviewRecording` roll-back branch (`!rosterHas(...)`), even if `artifactAbs` was already unlinked on an earlier attempt (`os.IsNotExist(err)`), `RecoverReviewRecording` MUST call `syncParentDir(filepath.Dir(artifactAbs))` and `syncParentDir(filepath.Dir(manifestAbs))` before removing `intentAbs`, retaining `intentAbs` and returning an error wrapping `ErrAtomicWriteParentSync` if any parent-directory sync fails, and after `os.Remove(intentAbs)` succeeds it also syncs `filepath.Dir(intentAbs)`.
  3. **`internal/ops/containment.go`**:
     - In `ResolveContainedPath(root, candidate string)` / `walkResolve(start, rest string)`:
       - Reject any component of `rest` that contains `:` (Windows Alternate Data Stream syntax such as `file.txt:stream` or drive-colon injection inside a segment) on **all operating systems** with `ErrPathEscape`.
       - Reject any component of `rest` that ends with a trailing `.` or ASCII space (when not `.` or `..`) or whose base stem (before the first `.`) matches a Windows reserved device name (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM0`..`COM9`, `LPT0`..`LPT9`, including superscript digits `\u00b9`, `\u00b2`, `\u00b3`, case-insensitively) on **all operating systems** with `ErrPathEscape`.
  4. **Unit Tests (`internal/ops/exec_test.go`, `internal/ops/atomicwrite_test.go`, `internal/ops/reviewrecord_test.go`, `internal/ops/containment_test.go`)**:
     - Test `ExecFixedArgv` stdout and stderr cap overflow returning `ErrExecOutputTooLarge`.
     - Test `ExecFixedArgv` rejecting a bare executable resolved via `.` in `PATH` (`ErrExecNotAllowed`).
     - Test `ExecFixedArgv` rejecting an invalid, non-directory, or escaping `ExecSpec.Dir` (when `WorkspaceRoot` is set or when `Dir` traverses `..` after a symlink), plus a **relative `ExecSpec.Dir` with outside-`WorkspaceRoot` `cwd` regression test** in `internal/ops/exec_test.go` where the caller's current working directory (`cwd`) is outside `spec.WorkspaceRoot` and `spec.Dir` is a relative subdirectory (`"child"`), proving that `ExecFixedArgv` sets `cmd.Dir = resolvedDir` and executes the subprocess inside `resolvedDir` (`<WorkspaceRoot>/child`) rather than `<cwd>/child`.
     - Test `AtomicWriteFile` / `AtomicWriteFunc` refusing to overwrite a symlink destination (leaving both the symlink and its target untouched) and invoking parent-directory `fsync` after rename on POSIX (returning an error wrapping `ErrAtomicWriteParentSync` when `syncParentDir` fails in `internal/ops/atomicwrite_test.go`).
     - Test injected parent-directory sync failures (`syncParentDir` returning an error wrapping `ErrAtomicWriteParentSync`) in `internal/ops/reviewrecord_test.go` for (a) **distinct-directory intent-parent sync failure** during `createExclusive` where `intentAbs` resides in `docs/reviews/` and `artifactAbs` resides in `docs/reviews/review-history/` (proving `RecordReviewResult` aborts before writing `artifactAbs` in `docs/reviews/review-history/`, removes `intentAbs`, returns an error wrapping `ErrAtomicWriteParentSync`, and leaves `artifactAbs`, `manifestAbs`, and `planAbs` untouched), (b) **distinct-directory rollback durability failure** where `p.artifactAbs` is in `docs/reviews/review-history/` and `p.intentAbs` is in `docs/reviews/`, `rollback` deletes `p.artifactAbs` (and/or a newly created `p.manifestAbs`), and an injected `syncParentDir` failure on `docs/reviews/review-history/` during `rollback` causes `rollback` to retain `.review-pending.json` in `docs/reviews/` until a subsequent `RecoverReviewRecording` call succeeds in syncing `docs/reviews/review-history/`, (c) artifact rename, (d) manifest rename, and (e) recovery plan rename — including a **recovery retry durability regression test** where Recovery #1 renames `PlanNew` onto `planAbs` and fails in `syncParentDir` (retaining `.review-pending.json`), Recovery #2 sees `sha256Hex(plan) == sha256Hex(in.PlanNew)` in the matching-hash branch, retries `syncParentDir`, fails, and still retains `.review-pending.json`, and Recovery #3 with `syncParentDir` succeeding finally removes `.review-pending.json` and returns `RecoveryRolledForward`.
     - Test `ResolveContainedPath` rejecting Windows Alternate Data Streams (`a.txt:$DATA`, `sub/file.txt:secret`) and reserved device names (`CON`, `nul.txt`, ` Aux .md`, `com1.tar.gz`, `LPT9`, `trailing.`) on all platforms with `ErrPathEscape`.
* **Verification**:
  * `go test -v ./internal/ops/...`

### Unit 5 (`217.005-T`): `A602872A` & `730C7684` — Atomic Template, Mirror, and Manifest Activation for Stage MCP Review Tool Grants and Orchestrator Backlogit Tool Narrowing

* **Harness Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Dependencies**: `217.001-T`, `217.002-T`, `217.003-T`, `217.004-T` (`blocks`)
* **Execution Posture**: `atomic-activation` (D2 `ACTIVATE` — zero `.go` files modified)
* **Files Affected**:
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` (`A602872A`)**:
     - In `templates/agents/_stage.agent.md.tmpl`, update frontmatter `tools:` to include `gsd/review_record-result, gsd/review_recover-recording`:
       `tools: vscode, execute, read, agent, edit, search, todo, memory, gsd/review_record-result, gsd/review_recover-recording, {{BACKLOG_TOOLS_GUARDED}}`
     - In `.github/agents/_stage.agent.md`, add `gsd/review_record-result, gsd/review_recover-recording` to the frontmatter `tools:` list and align the `backlogit/*` entries with `checkpoint.BacklogitToolDeclarations()` (excluding `backlogit_create_checkpoint`).
  2. **`templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` (`730C7684`)**:
     - In `templates/agents/_orchestrator.agent.md.tmpl`, replace `{{BACKLOG_TOOLS}}` with `{{BACKLOG_TOOLS_GUARDED}}` on the frontmatter `tools:` line:
       `tools: vscode, execute, read, agent, edit, search, todo, memory, {{BACKLOG_TOOLS_GUARDED}}`
     - In `.github/agents/_orchestrator.agent.md`, replace `'backlogit/*'` on the frontmatter `tools:` line with the enumerated `checkpoint.BacklogitToolDeclarations()` list (`backlogit/backlogit_abandon_checkpoint, ..., backlogit/backlogit_update_item`), ensuring `backlogit_create_checkpoint` and `'backlogit/*'` do not appear.
  3. **`.gsd/harness-manifest.yaml`**:
     - Refresh the LF-normalized SHA-256 checksums (`git cat-file -p :<path>`) for `.github/agents/_stage.agent.md` and `.github/agents/_orchestrator.agent.md` in the same atomic commit.
* **Verification**:
  * `go test -count=1 ./...`
  * `go run ./cmd/gsd verify-workspace --workspace . --json` (exits 0 with `blockers: 0`, `strict_schema_blockers: 0`, `warnings: 0`, `skipped: 0`).

## Dependency Order

* **Wave 1 (Independent Go Units — `harness-surface:harness-architect`)**:
  * `217.001-T` (Unit 1: `internal/bundle` + `internal/harnessread` bounded streaming reader)
  * `217.002-T` (Unit 2: `internal/gates/holds.go` + `internal/cli/cli.go` fail-closed queue-item & backlog-root hold scan)
  * `217.003-T` (Unit 3: `internal/ops/reviewrecord.go` + `internal/ops/reviewlock_unix.go` + `internal/ops/reviewlock_windows.go` + `internal/ops/reviewops.go` per-manifest OS-released kernel lock & liveness coordination)
* **Wave 2 (Sequenced Go Unit — `harness-surface:harness-architect`, depends on `217.003-T`)**:
  * `217.004-T` (Unit 4: `internal/ops/exec.go` + `internal/ops/atomicwrite.go` + `internal/ops/reviewrecord.go` + `internal/ops/containment.go` execution, atomic-write `ErrAtomicWriteParentSync` + recorder rollback/recovery bookkeeping & path containment primitive hardening)
* **Wave 3 (Atomic Activation — `harness-surface:none`, depends on `217.001-T`..`217.004-T`)**:
  * `217.005-T` (Unit 5: Stage & Orchestrator agent templates, installed mirrors, and `.gsd/harness-manifest.yaml` checksums)

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — adds `Bundle.OpenFile` and `Bundle.ReadFileBounded` to `internal/bundle`, `LoadShipmentCoverageChecked` to `internal/gates`, `ErrRecordingActive` (`RECORDING_ACTIVE`) and `ErrAtomicWriteParentSync` to `internal/ops`, `ErrExecOutputTooLarge` and `MaxOutputBytes`/`WorkspaceRoot` to `internal/ops.ExecSpec`, and updates Stage/Orchestrator agent frontmatter tool declarations.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — hardens `ExecFixedArgv` against output OOM, `PATH=.` hijacks, and `ExecSpec.Dir` escapes; hardens `ResolveContainedPath` against Windows ADS (`:`) and reserved device names; enforces fail-closed hold scanning on malformed queue items; and narrows the Orchestrator's `'backlogit/*'` wildcard.
* **migration, backfill, destructive data/config action, or irreversible step**: **absent**.
* **external integration, operator checkpoint, or external dependency**: **present** — updates Stage and Orchestrator MCP tool grants in `.github/agents/` and `templates/agents/`.
* **high runtime, rollout, or rollback risk**: **present** — modifies manifest-tracked installed agent mirrors (`.github/agents/_stage.agent.md`, `.github/agents/_orchestrator.agent.md`) and core `internal/ops` / `internal/gates` substrates.

Requires plan hardening: yes

## Runtime Verification and Closure

* **Changed Runtime Surfaces**:
  * `runtime_surfaces.cli: true` (`gsd harness resolve`, `gsd gate pipeline-topology`, `gsd gate dag-readiness`, `gsd op review record-result`, `gsd op review recover-recording`, `gsd verify-workspace`).
* **Runtime Verification Probes**:
  1. `go build -o gsd.exe ./cmd/gsd && .\gsd.exe --help` (exits 0).
  2. `.\gsd.exe verify-workspace --workspace . --json` (exits 0; `blockers: 0`, `warnings: 0`, `skipped: 0`).
  3. `.\gsd.exe checkpoint scan --json` (exits 0; `blocking.count: 0`).
  4. `.\gsd.exe gate dag-readiness --workspace . --json` (exits 0; `status: "ok"`).
  5. `go test -count=1 ./...` (exits 0 across all packages).
* **Operational Closure Expectations**:
  * Post-merge closure artifact `docs/closure/224-S-217-F-post-merge-closure.md` with runtime command validator evidence, rollback procedure (`git revert -m 1 <merge_sha>`), and P-020 context compaction.

## Plan Hardening

### 1. Risk Triggers and Protected Invariants

* **Trigger 1 (`9152666E` — Bounded Bundle Streaming & Reader Reservation Integrity, Unit 1)**:
  * *Invariant P-BND-1*: `Bundle.ReadFileBounded(relPath, maxBytes)` MUST check `declared > maxBytes` *before* allocating a buffer or reading from the ZIP entry stream, saturate `maxBytes + 1` at `math.MaxInt64` to prevent integer overflow, and read through `io.LimitReader(rc, limit)` so a spoofed ZIP header whose decompressed stream exceeds `maxBytes` is rejected at `maxBytes + 1` bytes.
  * *Invariant P-BND-2*: `readHomeZip` in `internal/harnessread/reader.go` MUST preserve monotonic `filesClaimed` and `bytesReserved` accounting across all success and error paths, matching existing `harnessread` and `harnesssurfaces` contracts.
* **Trigger 2 (`F7ECBA29` — Fail-Closed Queue-Item & Backlog-Root Hold Scan, Unit 2)**:
  * *Invariant P-HLD-1*: `loadHoldItems` MUST fail closed on any `.md` file in `queue/` that is a symlink, lacks YAML frontmatter, has malformed YAML frontmatter, or lacks a non-empty `id`, and `EvaluateWorkspaceHolds` / `LoadShipmentCoverageChecked` MUST fail closed when `backlogroot.Resolve` returns an error or an empty root.
  * *Invariant P-HLD-2*: In `runGatePipelineTopology`, any error returned by `EvaluateWorkspaceHolds` MUST emit `STASH_HOLD_SCAN_UNAVAILABLE` (`holdUnavailable = true`) and MUST NEVER be overridden by `--force`, whereas `SHIPMENT_ON_HOLD` remains overridable via CLI `--force` only when `AppendForceAudit` writes a durable force-audit log naming `SHIPMENT_ON_HOLD`.
* **Trigger 3 (`E1A8A538` & `610CBAA9` — Review Recorder Lock Ordering, Liveness, Canonical Manifest Identity, Symlink-Leaf Refusal & OS-Released Kernel Lock Recovery, Unit 3)**:
  * *Invariant P-REC-1*: `RecordReviewResult` MUST acquire the per-manifest exclusive OS-released kernel file lock (`<canonical manifest dir>/.<canonical manifest base>.review.lock`) *before* `prepareRecording` reads the plan, manifest, or artifact paths. `acquireManifestLock` MUST first resolve the canonical manifest identity via `manifestAbs, mRel, err := containedRel(realRoot, root, manifestPath)` (so any in-workspace symlink alias `alias.md -> manifest.md` and `manifest.md` derive the exact same canonical `.manifest.md.review.lock` and `.manifest.md.review-pending.json`), ensure the canonical parent directory `filepath.Dir(manifestAbs)` exists and is contained, and construct `lockAbs = filepath.Join(filepath.Dir(manifestAbs), "."+filepath.Base(manifestAbs)+".review.lock")` without ever passing `lockAbs` itself through `containedRel` / `ResolveContainedPath` / `EvalSymlinks`, rejecting any symlink, reparse point, or non-regular file at `lockAbs` via `os.Lstat(lockAbs)` before opening and via no-follow open: on Unix (`internal/ops/reviewlock_unix.go`, `//go:build !windows`) via `os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)` + `syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)` (`EWOULDBLOCK`/`EAGAIN` -> `ErrRecordingActive`) + `os.SameFile` inode-identity verification (`f.Stat()` vs `os.Lstat(lockPath)`), unlinking `lockPath` while still holding `LOCK_EX` before `LOCK_UN` and `f.Close()`; on Windows (`internal/ops/reviewlock_windows.go`, `//go:build windows`) via `syscall.CreateFile` with `GENERIC_READ|GENERIC_WRITE`, `shareMode = 0`, `OPEN_ALWAYS`, and `FILE_ATTRIBUTE_NORMAL | 0x00200000` (`FILE_FLAG_OPEN_REPARSE_POINT`, without `FILE_FLAG_DELETE_ON_CLOSE`), verifying via `syscall.GetFileInformationByHandle` that the open handle is neither `FILE_ATTRIBUTE_REPARSE_POINT` (`0x0400`) nor a directory before writing metadata, and unlinking `lockPath` on `release()` only after verifying `os.Lstat(lockPath)` is a regular non-reparse file (`ERROR_SHARING_VIOLATION` -> `ErrRecordingActive`).
  * *Invariant P-REC-2*: `RecoverReviewRecording` (and `RecordReviewResult`) MUST acquire the same per-manifest OS-released kernel lock *before* reading `.review-pending.json` (or running `prepareRecording`). While any live holder owns the lock, concurrent callers (including callers invoked via an in-workspace manifest symlink alias `alias.md -> manifest.md`) immediately receive `ErrRecordingActive` (`RECORDING_ACTIVE`) without modifying `.review-pending.json` or the in-flight artifact; if an owning process crashes or is killed (`SIGKILL` / `TerminateProcess`), the OS kernel automatically releases the lock handle and serializes subsequent reclaimers so at most one reclaimer acquires `<manifest>.review.lock` while any concurrent reclaimer receives `ErrRecordingActive`, verified by an active-holder contention test, an alias-versus-target manifest contention regression test, a killed-subprocess (`cmd.Process.Kill()`) crash-recovery regression test, a deterministic two-reclaimer regression test, and a symlinked lock-leaf regression test in `internal/ops/reviewrecord_test.go`.
* **Trigger 4 (`02D81D6E` — `internal/ops` Execution, AtomicWrite & Path Containment Hardening, Unit 4)**:
  * *Invariant P-PRM-1*: `ExecFixedArgv` MUST cap both stdout and stderr at `MaxOutputBytes` (default 16 MiB) and return `ErrExecOutputTooLarge` on overflow, reject relative or `exec.ErrDot` `LookPath` results for bare executables with `ErrExecNotAllowed`, validate `ExecSpec.Dir` when non-empty (resolving `resolvedDir, err := ResolveContainedPath(spec.WorkspaceRoot, spec.Dir)` when `spec.WorkspaceRoot != ""` or canonicalizing `spec.Dir` to an absolute canonical path via `filepath.Abs` + `filepath.EvalSymlinks` when `spec.WorkspaceRoot == ""`, and verifying via `os.Stat(resolvedDir)` that `resolvedDir` is an existing directory), and assign `cmd.Dir = resolvedDir` (never the raw `spec.Dir`), verified by a regression test in `internal/ops/exec_test.go` where the caller's `cwd` is outside `spec.WorkspaceRoot` and `spec.Dir` is a relative subdirectory (`"child"`).
  * *Invariant P-PRM-2*: `ResolveContainedPath` MUST reject Windows Alternate Data Streams (`:` in any path component) and Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM0`..`COM9`, `LPT0`..`LPT9`, with or without extensions, case-insensitively) on all platforms with `ErrPathEscape`.
  * *Invariant P-PRM-3*: `AtomicWriteFunc` / `AtomicWriteFile` (`internal/ops/atomicwrite.go`) MUST inspect `os.Lstat(resolvedTarget)` before writing/renaming and refuse when the destination is a symlink (`info.Mode()&os.ModeSymlink != 0`) or non-regular file, and on POSIX (`runtime.GOOS != "windows"`) MUST open `filepath.Dir(resolvedTarget)` read-only and invoke `dir.Sync()` after `os.Rename(tmpPath, resolvedTarget)` succeeds (tolerating `EINVAL`/`ENOTSUP`/`EBADF` where directory `fsync` is unsupported while wrapping real post-rename directory-sync I/O errors in `ErrAtomicWriteParentSync`). In `internal/ops/reviewrecord.go`, `createExclusive(p.intentAbs, p.intentBytes)` MUST call `syncParentDir(filepath.Dir(p.intentAbs))` immediately after `f.Sync()` and `f.Close()`, before `wrote.intent = true` and before any artifact directory creation or artifact write in `review-history/` occurs (removing `p.intentAbs` and returning an error wrapping `ErrAtomicWriteParentSync` on failure without creating or mutating `p.artifactAbs`, `p.manifestAbs`, or `p.planAbs`); `recordReviewResult` MUST check `errors.Is(err, ErrAtomicWriteParentSync)` on artifact, manifest, and plan `AtomicWriteFile` calls and set `wrote.artifact = true`, `wrote.manifest = true`, or `wrote.plan = true` before calling `rollback(err)`; `rollback` MUST call `syncParentDir(filepath.Dir(p.manifestAbs))` immediately after `os.Remove(p.manifestAbs)` (when `wrote.manifest` is true and `p.manifestOld == nil`) and `syncParentDir(filepath.Dir(p.artifactAbs))` immediately after `os.Remove(p.artifactAbs)` (when `wrote.artifact` is true), appending any sync errors to `rerrs` so any failure to sync a rollback-mutated directory retains `p.intentAbs` (`rollback incomplete, intent marker retained`) and only when all rollback restores/deletions and their parent-directory syncs succeed does `rollback` remove `p.intentAbs` and sync `filepath.Dir(p.intentAbs)`; and `RecoverReviewRecording` MUST require a successful `syncParentDir` on the plan, manifest, and artifact parent directories on the roll-forward branch even when `sha256Hex(plan) == sha256Hex(in.PlanNew)` (the matching-hash branch) and on the roll-back branch (`!rosterHas(...)`) on `filepath.Dir(artifactAbs)` and `filepath.Dir(manifestAbs)` even if `artifactAbs` was already unlinked on an earlier attempt (`os.IsNotExist(err)`) before removing `.review-pending.json` (retaining `.review-pending.json` on any sync failure and clearing it only after durability succeeds), verified by a distinct-directory intent-parent sync failure test, a distinct-directory rollback durability failure test, injected post-rename parent-directory sync failure tests, and a multi-retry recovery durability test in `internal/ops/reviewrecord_test.go`.
* **Trigger 5 (`A602872A` & `730C7684` — D2 Atomic Agent Tool Activation & Checksum Parity, Unit 5)**:
  * *Invariant P-ACT-1*: Unit 5 (`217.005-T`) carries `harness-surface:none`, modifies zero `.go` files, preserves `TestNoInventoriedProducerDeclaresTheRawTool`, `TestOperationSubstrateActivationContract`, and `TestToolScopeWholeCorpusParity`, and refreshes `.gsd/harness-manifest.yaml` checksums from LF-normalized staged blobs in the same atomic commit.

### 2. Reinforced Instructions and Learnings Consulted

* `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` — saturate `limit+1` lookahead and validate path components in order.
* `docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md` — narrow `backlogit` tool grants to `checkpoint.BacklogitTools` without adding non-producer agents to `schemas/checkpoint-producer-inventory.json`.
* `docs/compound/2026-10-28-review-authority-admission-pitfalls.md` — preserve 3-file review recorder invariants across crash and recovery paths.
* `docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md` — fail closed on every gate input (`loadHoldItems`, `EvaluateWorkspaceHolds`, `LoadShipmentCoverageChecked`).

### 3. Risky Action Classification (`strict-safety`)

| ProposedAction | Target Surface | ActionRisk | Approval / Pre-Authorization | Rollback / Mitigation |
|---|---|---|---|---|
| `AddBoundedBundleReaderAndWireHarnessRead` | `internal/bundle/bundle.go`, `internal/harnessread/reader.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; unit tests verify both ZIP and directory bundle modes |
| `FailClosedQueueAndRootHoldScan` | `internal/gates/holds.go`, `internal/cli/cli.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; unit and CLI tests verify fail-closed `STASH_HOLD_SCAN_UNAVAILABLE` |
| `AddPerManifestReviewLockAndLivenessCheck` | `internal/ops/reviewrecord.go`, `internal/ops/reviewlock_unix.go`, `internal/ops/reviewlock_windows.go`, `internal/ops/reviewops.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; crash-simulation, killed-subprocess stale-lock reclaim, and deterministic two-reclaimer concurrency tests verify OS kernel lock lifecycle |
| `HardenExecAtomicWriteAndContainmentPrimitives` | `internal/ops/exec.go`, `internal/ops/atomicwrite.go`, `internal/ops/reviewrecord.go`, `internal/ops/containment.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; cross-platform unit tests verify output bounds, `LookPath`, `Dir`, `AtomicWrite` symlink refusal + parent-dir `fsync` (`ErrAtomicWriteParentSync`) + recorder rollback/recovery bookkeeping, ADS, and device names |
| `ActivateStageAndOrchestratorToolGrants` | `templates/agents/**`, `.github/agents/**`, `.gsd/harness-manifest.yaml` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | LF-normalized index-blob SHA-256 verification before commit; `git revert` restores all files atomically |

### 4. Added Verification, Rollback, Monitoring, and Operator-Checkpoint Detail

* **Pre-commit Index-Snapshot Verification (Unit 5)**: Stage modified files first, compute SHA-256 over `git cat-file -p :<path>` (LF-normalized index blob) for `.github/agents/_stage.agent.md` and `.github/agents/_orchestrator.agent.md`, update `.gsd/harness-manifest.yaml` `artifacts[].checksum`, stage `.gsd/harness-manifest.yaml`, and verify `go test ./...` and `gsd verify-workspace --workspace . --json` before committing.
* **Rollback Procedure**: Whole-shipment rollback via `git revert -m 1 <merge_commit_sha>`; per-unit rollback via `git revert <unit_commit_sha>`.
* **Unresolved Operator Decisions**: None.

## Plan Review

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* **Declared Degradation (P-012)**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass`
* **Manifest Authority**: `docs/reviews/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review.md` (`latest_attempt: 6`, `verdict: PASS`, `plan_revision: 6`)
* **Immutable Attempt Artifacts**:
  * Attempt 1 (`plan_revision: 1`): `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-01.md`
  * Attempt 2 (`plan_revision: 2`): `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-02.md`
  * Attempt 3 (`plan_revision: 3`): `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-03.md`
  * Attempt 4 (`plan_revision: 4`): `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-04.md`
  * Attempt 5 (`plan_revision: 5`): `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-05.md`
  * Attempt 6 (`plan_revision: 6`): `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-06.md`
* **Plan Hardening Gate (P-006)**: Required (`Requires plan hardening: yes`) and satisfied (`## Plan Hardening` present with protected invariants P-BND-1..P-ACT-1 and `strict-safety` `ProposedAction` / `ActionRisk` table).

### Persona Coverage

| Persona | Installed Identity File | Execution Mode | Findings | Verdict |
|---|---|---|---|---|
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Go Reviewer** | `.github/agents/subagents/correctness-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Inline persona pass | 0 findings | PASS |
| **Learnings Researcher** | `.github/agents/subagents/learnings-researcher.agent.md` | Inline persona pass | 0 findings | PASS |
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Inline persona pass | 0 findings | PASS |
| **Agent-Native Parity Reviewer** | `.github/agents/subagents/agent-native-parity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Template Integrity Reviewer** | `.github/agents/subagents/template-integrity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Schema-CLI-Docs Coupling Reviewer** | `.github/agents/subagents/schema-cli-docs-coupling-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |

### Findings by Severity

* **P0 / P1 / P2 / P3**: None (0 open). All 5 units honor P-004 `harness-surface` width isolation (`217.001-T`..`217.004-T` carry `harness-surface:harness-architect`; `217.005-T` carries `harness-surface:none`), D2 (`PREPARE -> VERIFY -> ACTIVATE`), and the 2-hour task granularity rule.
