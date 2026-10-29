---
title: "Deliberation: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants"
description: "Stage deliberation (P-021 C5/C6) for deferred-scope-expansion stash entries 9152666E, F7ECBA29, E1A8A538, 610CBAA9, A602872A, 730C7684, and 02D81D6E into Feature 217-F / Shipment 224-S"
doc_type: deliberation
date: 2026-10-29
status: decided
agent: stage
stash_entries:
  - "9152666E"
  - "F7ECBA29"
  - "E1A8A538"
  - "610CBAA9"
  - "A602872A"
  - "730C7684"
  - "02D81D6E"
requires_plan_hardening: "yes"
---

# Deliberation: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants

## 1. Problem Frame

Following the merge and post-merge closure of Track 8 (`223-S` / `216-F`, PR #49), Checkpoint Producer Guard (`180-S` / `172-F`, PR #43), and Safe Operation Primitives (`185-S` / `179-F`, PR #37), seven coherent P-021 C2 `DEFERRED SCOPE EXPANSION` entries remain in `.backlogit/stash.jsonl` across the Track 8 operation substrate, bundle/harness reader, hold-eligibility gate, and pipeline agent tool declarations:

1. **`9152666E` (`medium`, `task`, deferred from `223-S` / `216.001-T`, PR #48)**: `Bundle.ReadFile` in `internal/bundle/bundle.go` reads ZIP archive entries via an unbounded `io.ReadAll(rc)` (and directory files via `os.ReadFile`), while `internal/harnessread/reader.go` (`readHomeZip`) opens `zip.OpenReader` directly instead of routing through a bounded streaming API on `internal/bundle`. Adding a bounded streaming reader API (`Bundle.OpenFile` and `Bundle.ReadFileBounded`) to `internal/bundle` ensures all callers (including `internal/harnessread`, `internal/verifyworkspace`, and `internal/deploy`) enforce per-file and remaining-total byte limits before buffering a ZIP entry into memory.
2. **`F7ECBA29` (`low`, `task`, deferred from `223-S` / `216.004-T`, PR #49)**: `loadHoldItems` in `internal/gates/holds.go` silently skips `.md` queue files with missing or unparseable YAML frontmatter or missing `id`, `EvaluateWorkspaceHolds` returns an empty hold map (`holds, nil`) when `backlogroot.Resolve` returns an error or empty root, and `LoadShipmentCoverage` swallows both root-resolution and queue-item scan errors. A corrupt queue file or conflicting/missing backlog root can therefore hide an active hold rather than failing closed like `STASH_HOLD_SCAN_UNAVAILABLE`. We must make `loadHoldItems`, `EvaluateWorkspaceHolds`, and `LoadShipmentCoverage` fail closed on unreadable/unparseable queue items and unresolved backlog roots, and confirm the `--force` contract on `STASH_HOLD_SCAN_UNAVAILABLE` (never overridable) versus `SHIPMENT_ON_HOLD` (operator-only CLI override requiring durable `AppendForceAudit`, forbidden to agents).
3. **`E1A8A538` (`medium`, `task`, deferred from `223-S` / `216.002-T`, PR #49) + `610CBAA9` (`medium`, `task`, deferred from `223-S` / `216.002-T`, PR #49)**:
   - In `internal/ops/reviewrecord.go`, `RecordReviewResult` calls `prepareRecording` (reading the existing manifest, checking `r.Attempt == next`, and verifying artifact non-existence) *before* creating the exclusive `.review-pending.json` intent marker (`createExclusive(p.intentAbs, ...)`). Two concurrent `review_record-result` calls can both pass `prepareRecording` against the same snapshot; once the first finishes and removes `.review-pending.json`, the second can acquire `.review-pending.json` and overwrite the manifest and/or artifact from its stale snapshot.
   - Similarly, `RecoverReviewRecording` (`review_recover-recording`) inspects `.review-pending.json` without coordinating with an actively running `RecordReviewResult` process; if `RecoverReviewRecording` runs while `RecordReviewResult` is between `recordStepIntent` and `recordStepManifest`, recovery sees no roster entry yet and deletes the in-flight artifact and `.review-pending.json` marker out from under the active writer.
4. **`02D81D6E` (`low`, `task`, deferred from `185-S` / `179-F`, PR #37)**: Five defense-in-depth hardenings on `internal/ops` primitives:
   - Cap `ExecFixedArgv` stdout and stderr capture in `internal/ops/exec.go` so a runaway child process cannot exhaust memory.
   - Harden `ExecFixedArgv` / `rejectScriptExecutable` in `internal/ops/exec.go` when resolving allowlisted bare executable names via `exec.LookPath` against current-working-directory (`./` or `.` in `PATH`) hijack (e.g. `errors.Is(err, exec.ErrDot)` or relative paths resolved against `.`).
   - Validate `ExecSpec.Dir` (when non-empty) in `internal/ops/exec.go` (canonical directory existence, non-symlink/contained working directory check when `WorkspaceRoot` is supplied or canonical directory validation).
   - Harden `AtomicWriteFunc` / `AtomicWriteFile` in `internal/ops/atomicwrite.go` to: (i) refuse symlink (or non-regular file) destinations via `os.Lstat(path)` before writing/renaming over `path`, and (ii) perform a parent-directory `fsync` (`dir.Sync()` on `filepath.Dir(path)`) after `os.Rename(tmpName, path)` on POSIX (`runtime.GOOS != "windows"`).
   - Reject Windows Alternate Data Streams (`:` in any path component after volume stripping) and Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM0`..`COM9`, `LPT0`..`LPT9`, including superscript digits, with or without extensions, case-insensitively) across all platforms in `ResolveContainedPath` (`internal/ops/containment.go`).
5. **`A602872A` (`medium`, `task`, deferred from `223-S` / `216.005-T`, PR #49) + `730C7684` (`low`, `task`, deferred from `180-S` / `172.009-T`, PR #43)**:
   - Grant `gsd/review_record-result` and `gsd/review_recover-recording` to the Stage agent's `tools:` frontmatter list in `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` so Stage's `plan-review` gate can invoke the MCP tools directly in addition to the CLI fallback.
   - Narrow the Orchestrator agent's backlogit tool wildcard (`'backlogit/*'` in `.github/agents/_orchestrator.agent.md` and `{{BACKLOG_TOOLS}}` in `templates/agents/_orchestrator.agent.md.tmpl`) to `{{BACKLOG_TOOLS_GUARDED}}` / the enumerated `checkpoint.BacklogitTools` list so no pipeline agent surface declares raw `backlogit_create_checkpoint`.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Comment ID |
|---|---|---|---|---|---|---|
| `9152666E` | `task` / `medium` | `216.001-T` | `216-F` | `223-S` | `#48` | `PRRT_kwDOVWDC_s6xYBLU` (comment `4407584993`) |
| `F7ECBA29` | `task` / `low` | `216.004-T` | `216-F` | `223-S` | `#49` (reconciled from `N/A`) | `N/A` (local pre-PR review finding) |
| `E1A8A538` | `task` / `medium` | `216.002-T` | `216-F` | `223-S` | `#49` | `PRRC_kwDOVWDC_s8AAAABBrtSFw` (comment `4407906839`) |
| `610CBAA9` | `task` / `medium` | `216.002-T` | `216-F` | `223-S` | `#49` | `PRRC_kwDOVWDC_s8AAAABBrtSOw` (comment `4407906875`) |
| `A602872A` | `task` / `medium` | `216.005-T` | `216-F` | `223-S` | `#49` | `PRRC_kwDOVWDC_s8AAAABBrtSlw` (comment `4407906967`) |
| `730C7684` | `task` / `low` | `172.009-T` | `172-F` | `180-S` | `#43` (reconciled from `N/A`) | `N/A` (local pre-PR review finding) |
| `02D81D6E` | `task` / `low` | `179.006-T`, `179.004-T`, `179.002-T` | `179-F` | `185-S` | `#37` (reconciled from `N/A`) | `N/A` (local Correctness review P2/P3 finding) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across all active stash entries in `.backlogit/stash.jsonl` (including all 267 `DEFERRED SCOPE EXPANSION` entries) keyed on stash IDs, originating task/feature/shipment IDs, PR numbers, review-thread/comment IDs, and technical subject tokens (`Bundle.ReadFile`, `loadHoldItems`, `EvaluateWorkspaceHolds`, `RecordReviewResult`, `RecoverReviewRecording`, `review_record-result`, `_orchestrator.agent.md`, `ExecFixedArgv`, `ResolveContainedPath`):

* **`9152666E` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for bounded streaming reads in `internal/bundle` / `Bundle.ReadFile`.
* **`F7ECBA29` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for fail-closed queue-item / backlog-root hold scanning in `internal/gates/holds.go`.
* **`E1A8A538` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for `RecordReviewResult` per-manifest lock ordering before `prepareRecording`.
* **`610CBAA9` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for `RecoverReviewRecording` active-recorder liveness/lock coordination (`E1A8A538` and `610CBAA9` are distinct, complementary findings on writer lock ordering vs. recovery liveness coordination, grouped into Unit 3 `217.003-T`).
* **`A602872A` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for granting `review_record-result` and `review_recover-recording` MCP tools to `_stage.agent.md(.tmpl)`.
* **`730C7684` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for narrowing the Orchestrator agent's `'backlogit/*'` / `{{BACKLOG_TOOLS}}` wildcard to `checkpoint.BacklogitTools`.
* **`02D81D6E` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for `internal/ops` primitive hardenings (`ExecFixedArgv` output caps, `LookPath` dot rejection, `ExecSpec.Dir` validation, `AtomicWrite` symlink-destination refusal and POSIX parent-directory `fsync`, and Windows ADS/device-name rejection in `ResolveContainedPath`).

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Inspected Ship-owned post-merge closure records (`docs/closure/223-S-216-F-post-merge-closure.md`, `docs/closure/180-S-172-F-post-merge-closure.md`, and `docs/closure/185-S-179-F-post-merge-closure.md`) for every entry carrying `N/A` in any source-reference field, and updated the stash entries in place via `backlogit_stash_edit`:

* **`F7ECBA29`**: Captured during pre-PR local review on `216.004-T` (`223-S`) with `PR N/A, review thread N/A`. Reconciled originating PR to **`PR #49`** from `docs/closure/223-S-216-F-post-merge-closure.md` (merge commit `b82c2710b1435860f2690b18cee969cd591b0f99`) and updated `F7ECBA29` in place via `backlogit_stash_edit`. `review thread: N/A` stands as a truthful terminal record ("no late identifier found — local pre-PR review finding").
* **`730C7684`**: Captured during pre-PR local review on `172.009-T` (`180-S`) with `PR N/A, review thread N/A`. Reconciled originating PR to **`PR #43`** from `docs/closure/180-S-172-F-post-merge-closure.md` (merge commit `53c31cd1ae94cef92751ae4ae46c4958969d2df4`) and updated `730C7684` in place via `backlogit_stash_edit`. `review thread: N/A` stands as a truthful terminal record ("no late identifier found — local pre-PR review finding").
* **`02D81D6E`**: Captured during pre-PR local Correctness review on `179.006-T`/`179.004-T`/`179.002-T` (`185-S`) with `PR N/A, thread N/A`. Reconciled originating PR to **`PR #37`** from `docs/closure/185-S-179-F-post-merge-closure.md` (merge commit `d0011bda982043635d664d87a557222f26aaff91`) and updated `02D81D6E` in place via `backlogit_stash_edit`. `review thread: N/A` stands as a truthful terminal record ("no late identifier found — local Correctness review finding").
* **`E1A8A538`**: Captured with `PR #49, review-thread comment 4407906839 (PRRC_kwDOVWDC_s8AAAABBrtSFw), thread N/A id at capture`. The concrete comment node ID `PRRC_kwDOVWDC_s8AAAABBrtSFw` (comment `4407906839`) on `PR #49` is already recorded; no additional thread identifier required.

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` (`confidence: high`)**:
   - Bounded readers must reject or default negative bounds and saturate `limit+1` at `math.MaxInt64` so `io.LimitReader(r, limit+1)` never overflows to a negative number.
   - Path containment must validate each component in order before following symlinks and reject Windows-specific device/stream ambiguities on all host OSes.
2. **`docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md` (`confidence: high`)**:
   - `TestInstalledAndTemplateCopiesAgree` in `internal/checkpoint/activation_test.go` asserts that every `KindAgent` entry in `schemas/checkpoint-producer-inventory.json` carries a `checkpoint-producer:` marker and invokes `gsd checkpoint create --state-dump-file` and `gsd checkpoint scan --json`. Because the Orchestrator is NOT a checkpoint producer (it never creates checkpoints), narrowing `_orchestrator.agent.md(.tmpl)` to `{{BACKLOG_TOOLS_GUARDED}}` / `checkpoint.BacklogitToolDeclarations()` must NOT add Orchestrator as a `checkpoint-producer` in `schemas/checkpoint-producer-inventory.json`; instead, we narrow its frontmatter `tools:` declaration directly and verify via `gsd verify-workspace` and unit tests.
3. **`docs/compound/2026-10-28-review-authority-admission-pitfalls.md` (`confidence: high`)**:
   - `RecordReviewResult` and `RecoverReviewRecording` must preserve the invariant that a manifest never references a missing artifact and an unreferenced artifact exists only while a pending recording marker exists.
4. **`docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md` (`confidence: high`)**:
   - Any gate input (`EvaluateWorkspaceHolds`, `loadHoldItems`, `LoadShipmentCoverage`) must fail closed on malformed or unreadable files rather than silently skipping them.

## 4. Options & Chosen Direction

### 4.1 Unit 1 (`217.001-T`): `9152666E` — Bounded Streaming Reader API in `internal/bundle` & `internal/harnessread`

* **Options Considered**:
  * *Option A*: Keep `Bundle.ReadFile` unbounded and only check `UncompressedSize64` in `internal/harnessread`. Rejected: leaves `Bundle.ReadFile` unbounded for other callers (`verifyworkspace`, `deploy`) and duplicates ZIP entry lookup logic in `internal/harnessread`.
  * *Option B (Chosen)*: Add `OpenFile(relPath string) (io.ReadCloser, int64, error)` and `ReadFileBounded(relPath string, maxBytes int64) ([]byte, error)` (plus `ErrEntryTooLarge` and `DefaultMaxBundleFileBytes = 16 << 20`) to `internal/bundle/bundle.go`, make `Bundle.ReadFile(relPath)` delegate to `b.ReadFileBounded(relPath, DefaultMaxBundleFileBytes)`, and wire `internal/harnessread/reader.go` (`readHomeZip`) to use `bundle.Open(r.homeZip)` + `b.OpenFile(want)` with `io.LimitReader(rc, int64(bound)+1)`.
* **Chosen Direction**:
  1. In `internal/bundle/bundle.go`:
     - Define `DefaultMaxBundleFileBytes int64 = 16 << 20` (16 MiB) and `ErrEntryTooLarge = errors.New("bundle entry exceeds size limit")`.
     - Add `func (b *Bundle) OpenFile(relPath string) (io.ReadCloser, int64, error)` which normalizes `relPath`, rejects non-regular files (`!zf.Mode().IsRegular()` in ZIP mode; `!info.Mode().IsRegular()` in directory mode), checks for `uint64` -> `int64` overflow on `zf.UncompressedSize64`, and returns the opened `io.ReadCloser` along with the declared uncompressed byte size (`int64`).
     - Add `func (b *Bundle) ReadFileBounded(relPath string, maxBytes int64) ([]byte, error)` which rejects `maxBytes < 0`, checks `declared > maxBytes` *before* reading or allocating (`fmt.Errorf("%w: %s (%d > %d)", ErrEntryTooLarge, norm, declared, maxBytes)`), saturates `limit := maxBytes + 1` against `math.MaxInt64`, reads via `io.ReadAll(io.LimitReader(rc, limit))`, and rejects streams whose actual decompressed byte length exceeds `maxBytes` (`int64(len(data)) > maxBytes`) with `ErrEntryTooLarge`.
     - Update `func (b *Bundle) ReadFile(relPath string) ([]byte, error)` to call `b.ReadFileBounded(relPath, DefaultMaxBundleFileBytes)` so no caller of `Bundle.ReadFile` ever performs an unbounded `io.ReadAll`.
  2. In `internal/harnessread/reader.go`:
     - Refactor `readHomeZip` to open the ZIP archive via `bundle.Open(r.homeZip)` (or use `b.OpenFile(want)`) so `internal/harnessread` enforces `limits.MaxFileBytes` and `remaining := limits.MaxTotalBytes - r.bytesReserved` against both the declared size and the streaming `io.LimitReader(rc, int64(bound)+1)` read before full buffering, mapping non-regular entries to `ErrNotRegularFile`, missing entries to `ErrPathNotFound`, and oversized declared/actual entries to `ErrFileSizeLimit` / `ErrTotalSizeLimit` while charging `r.bytesReserved` monotonically.
  3. Add regression tests in `internal/bundle/bundle_test.go` and `internal/harnesssurfaces/surfaces_test.go` covering oversized ZIP entries (both declared `UncompressedSize64 > maxBytes` and actual stream exceeding `maxBytes` / `MaxFileBytes` / `MaxTotalBytes`).

### 4.2 Unit 2 (`217.002-T`): `F7ECBA29` — Fail-Closed Queue-Item & Backlog-Root Hold Scanning in `internal/gates/holds.go` and `internal/cli/cli.go`

* **Options Considered**:
  * *Option A*: Keep skipping malformed `.md` files in `loadHoldItems` and only fail on `os.ReadFile` errors. Rejected: a truncated or corrupted queue item `.md` file with broken YAML frontmatter could silently drop a `hold` label, `custom_fields.hold`, or `HOLD GATE` shipment.
  * *Option B (Chosen)*: Make `loadHoldItems`, `EvaluateWorkspaceHolds`, and `LoadShipmentCoverageChecked` fail closed on any unreadable/unparseable queue item or unresolved/conflicting backlog root, and preserve the audited `--force` contract in `runGatePipelineTopology`.
* **Chosen Direction**:
  1. In `internal/gates/holds.go`:
     - In `loadHoldItems(queueDir string)`:
       - First inspect `queueDir` with `os.Lstat(queueDir)`: if it exists and is a symlink or not a directory (`info.Mode()&os.ModeSymlink != 0 || !info.IsDir()`), fail closed with an error. (If `os.IsNotExist(err)`, return an empty map so a newly initialized `.backlogit` without `queue/` yet remains valid when `.backlogit` itself exists.)
       - For every entry in `queueDir`: if `e.Type()&os.ModeSymlink != 0`, return an error (`queue entry %s is a symlink`). If `e.IsDir()` or `!strings.HasSuffix(strings.ToLower(e.Name()), ".md")`, skip non-markdown subdirectories/files as before.
       - For every `.md` file in `queueDir`: require valid YAML frontmatter (`m := frontmatterRegex.FindSubmatchIndex(raw); if m == nil { return nil, fmt.Errorf("queue entry %s: missing YAML frontmatter", e.Name()) }`), require clean YAML unmarshaling into a non-empty mapping (`if err := yaml.Unmarshal(raw[m[2]:m[3]], &fm); err != nil || fm == nil { return nil, fmt.Errorf("queue entry %s: invalid YAML frontmatter", e.Name()) }`), and require a non-empty `id` field (`id := strings.TrimSpace(fmt.Sprint(fm["id"])); if fm["id"] == nil || id == "" { return nil, fmt.Errorf("queue entry %s: missing id in frontmatter", e.Name()) }`).
     - In `EvaluateWorkspaceHolds(workspace string)`:
       - When `root, rerr := backlogroot.Resolve(workspace, nil)` returns `rerr != nil`, return `nil, fmt.Errorf("hold scan: %w", rerr)`.
       - When `root == ""`, return `nil, errors.New("hold scan: backlog storage root not found")`.
     - Add `LoadShipmentCoverageChecked(workspace string) (map[string][]string, error)` returning errors from `backlogroot.Resolve` (or `root == ""`) and `loadHoldItems`, while keeping `LoadShipmentCoverage(workspace string) map[string][]string` delegating to `LoadShipmentCoverageChecked` for backwards compatibility.
  2. In `internal/cli/cli.go`:
     - In `runGateDAGReadiness`: call `cov, cerr := gates.LoadShipmentCoverageChecked(workspace)` after `EvaluateWorkspaceHolds(workspace)` and return the degraded payload if `cerr != nil`.
     - In `runGatePipelineTopology`: confirm and preserve the `--force` contract:
       - Any error from `EvaluateWorkspaceHolds(workspace)` (stash scan failure, queue item read/parse failure, or unresolved/conflicting backlog root) sets `holdUnavailable = true` and emits token `STASH_HOLD_SCAN_UNAVAILABLE`, which `--force` **never overrides**.
       - `SHIPMENT_ON_HOLD` remains non-overridable by agents per Orchestrator/Ship policy instructions, while operator CLI `--force` overrides `SHIPMENT_ON_HOLD` only when `AppendForceAudit` writes a durable force-audit log naming `SHIPMENT_ON_HOLD`.
  3. Add unit and CLI regression tests in `internal/gates/holds_test.go` and `internal/cli/topology_branch_test.go` covering malformed queue-item YAML, missing frontmatter, missing `id`, missing/conflicting backlog roots, and `--force` refusal on queue-item/backlog-root hold scan errors.

### 4.3 Unit 3 (`217.003-T`): `E1A8A538` & `610CBAA9` — Per-Manifest Exclusive Locking & Recorder/Recovery Liveness Coordination in `internal/ops/reviewrecord.go`

* **Options Considered**:
  * *Option A*: Re-read the manifest after creating `.review-pending.json`, or use an unconditional `O_CREATE|O_EXCL` lock file without stale-owner detection. Rejected: re-reading after `.review-pending.json` does not prevent `RecoverReviewRecording` from deleting `.review-pending.json` and the in-flight artifact while `RecordReviewResult` is still running between `recordStepIntent` and `recordStepManifest`; and an unconditional `os.ErrExist` -> `ErrRecordingActive` rule on a filesystem lock file permanently wedges both `RecordReviewResult` and `RecoverReviewRecording` if a recorder process crashes or is killed (`SIGKILL` / `TerminateProcess`) before running `defer releaseManifestLock()`.
  * *Option B (Chosen)*: Introduce a per-manifest exclusive lock file (`<manifest dir>/.<manifest>.review.lock`) held across the entire critical section of both `RecordReviewResult` (acquired *before* `prepareRecording` / snapshot validation and released via token-verified `releaseManifestLock`) and `RecoverReviewRecording` (acquired before inspecting `.review-pending.json` and released via `defer`), paired with a **race-safe stale-owner lock & recovery protocol** (`pid`, `started_at`, `token` JSON payload + `isProcessAlive(pid)` liveness probe + initialization grace window + race-safe stale-lock reclaim on dead PID).
* **Chosen Direction**:
  1. In `internal/ops/reviewrecord.go`:
     - Define `ErrRecordingActive = errors.New("a review recording is currently active for this manifest")` (mapped in `reviewErrorResult` in `internal/ops/reviewops.go` to code `"RECORDING_ACTIVE"`).
     - Add helper `manifestLockRel(manifestRel string) string` returning `path.Join(path.Dir(manifestRel), "."+path.Base(manifestRel)+".review.lock")`.
     - Specify the **race-safe stale-owner lock & recovery protocol** in `acquireManifestLock(root, manifestPath string) (release func(), err error)`:
       - Resolves `lockAbs` via `containedRel(realRoot, root, manifestLockRel(manifestRel))` and ensures the parent directory exists (`os.MkdirAll(filepath.Dir(lockAbs), 0o755)`).
       - Generates a unique caller token (`<random-hex>`, e.g., 16 random bytes via `crypto/rand`) and acquires `lockAbs` via `O_WRONLY|O_CREATE|O_EXCL`, writing and fsyncing a structured JSON lock payload (`{"pid": <os.Getpid()>, "started_at": "<RFC3339Nano UTC>", "token": "<random-hex>", "manifest": "<manifestRel>"}`) before closing the creation handle (or via atomic temp-file + link/rename).
       - Release (`releaseManifestLock`) reads `lockAbs` and removes it **ONLY if** its recorded `"token"` matches the caller's token, preventing a delayed or stale holder from unlinking a newer holder's lock.
       - When `acquireManifestLock` (in both `RecordReviewResult` and `RecoverReviewRecording`) observes `os.ErrExist`, it reads and parses `lockAbs` and checks owner liveness via a cross-platform `isProcessAlive(pid int) bool` helper (plus a brief initialization grace window, e.g., `lockInitGraceWindow = 2 * time.Second`, for a newly created zero-byte/partial lock file still in the middle of writing its JSON payload):
         - If `pid == os.Getpid()` or `isProcessAlive(pid) == true` (the owning process is alive): return `ErrRecordingActive` (refusing both concurrent `RecordReviewResult` and `RecoverReviewRecording`).
         - If `isProcessAlive(pid) == false` (the owning process terminated abruptly without running `defer releaseManifestLock()`, or the lock file is corrupt/empty past the initialization grace window): perform a **race-safe stale-lock reclaim** — re-read and verify `lockAbs`'s bytes and `ModTime` are unchanged from the dead-owner snapshot, remove the stale lock file (or replace via atomic rename/re-create), and retry `O_CREATE|O_EXCL` acquisition; if another process won the race, re-evaluate under the bounded retry loop.
     - In `recordReviewResult(root string, r ReviewResult, hook func(step string) error) error`:
       - Acquire `release, err := acquireManifestLock(root, r.ManifestPath)` **before** calling `prepareRecording(root, r)`, and `defer release()` so the lock is held through `prepareRecording`, `recordStepIntent`, `recordStepArtifact`, `recordStepManifest`, `recordStepPlan`, `recordStepFinish`, and any rollback.
     - In `RecoverReviewRecording(root, manifestRel string) (RecoveryOutcome, error)`:
       - Acquire `release, err := acquireManifestLock(root, manifestRel)` (and `defer release()`) **before** reading `.review-pending.json`. If the lock is held by a live recorder (`ErrRecordingActive`), `RecoverReviewRecording` immediately refuses with `ErrRecordingActive` without touching `.review-pending.json` or the in-flight artifact; if the prior recorder crashed abruptly and left a dead-PID lock file, `acquireManifestLock` reclaims the stale lock race-safely and proceeds to roll back or roll forward `.review-pending.json`.
  2. In `internal/ops/reviewops.go`:
     - Map `errors.Is(err, ErrRecordingActive)` to refusal code `"RECORDING_ACTIVE"` in `reviewErrorResult(err)`.
  3. Add concurrency, liveness, and crash-recovery regression tests in `internal/ops/reviewrecord_test.go`:
     - Keep the `errSimulatedCrash` test for mid-write rollback/roll-forward verification.
     - Concurrent `RecordReviewResult` calls on the same manifest cannot both pass `prepareRecording` on a stale snapshot or overwrite an immutable artifact.
     - Calling `RecoverReviewRecording` while `recordReviewResult` is paused in its step hook (live PID) is refused with `ErrRecordingActive` and leaves both `.review-pending.json` and the in-flight artifact intact so the active recorder finishes cleanly.
     - Add a **killed-subprocess (or dead-PID uncleaned lock) crash-recovery regression test** where a child subprocess (or simulated abrupt crash that leaves `<manifest>.review.lock` with a dead PID and `.review-pending.json` on disk without running `defer release()`) terminates abruptly, and verify that both `RecoverReviewRecording` and a subsequent `RecordReviewResult` detect the dead PID, reclaim the stale `<manifest>.review.lock` race-safely, and succeed (while a live-PID lock still returns `ErrRecordingActive`).

### 4.4 Unit 4 (`217.004-T`): `02D81D6E` — Harden `internal/ops` Execution, AtomicWrite, and Path Containment Primitives (`internal/ops/exec.go`, `internal/ops/atomicwrite.go`, and `internal/ops/containment.go`)

* **Options Considered**:
  * *Option A*: Leave `ExecFixedArgv` stdout/stderr unbounded, omit `AtomicWrite` symlink-destination refusal and POSIX parent-directory `fsync`, or only add Windows device-name checks on `runtime.GOOS == "windows"`. Rejected: drops part of `02D81D6E`'s scope (`AtomicWrite` parent-directory `fsync` and symlink-destination semantics), leaves an OOM vector in `ExecFixedArgv`, and violates cross-platform path-containment parity.
  * *Option B (Chosen)*: Deliver 100% of `02D81D6E` in Unit 4 (`217.004-T`) by hardening `internal/ops/exec.go` (output buffer caps, bare-executable `LookPath` dot/relative-path rejection, `ExecSpec.Dir` validation), `internal/ops/atomicwrite.go` (symlink-destination refusal via `os.Lstat` and POSIX parent-directory `fsync` after rename), and `internal/ops/containment.go` (cross-platform Windows ADS `:` and reserved device-name rejection).
* **Chosen Direction**:
  1. In `internal/ops/exec.go`:
     - **Output buffer cap**: Add `DefaultMaxExecOutputBytes int64 = 16 << 20` (16 MiB), optional `MaxOutputBytes int64` on `ExecSpec` (defaulting to `DefaultMaxExecOutputBytes` when `<= 0`), and `ErrExecOutputTooLarge = errors.New("exec output exceeds limit")`. Capture `cmd.Stdout` and `cmd.Stderr` through a `boundedBuffer` writer that stops buffering past `limit` and marks overflow; if either stdout or stderr overflows `limit`, `ExecFixedArgv` returns `ErrExecOutputTooLarge`.
     - **Bare-executable `LookPath` & relative-path hardening**:
       - When `exe` is a bare executable name (no `/` or `\`), resolve `resolved, err := exec.LookPath(exe)`: if `errors.Is(err, exec.ErrDot)` or `!filepath.IsAbs(resolved)` (which happens when `LookPath` resolves against `.` in `PATH`), reject with `fmt.Errorf("%w: relative PATH resolution %q", ErrExecNotAllowed, exe)`! Pass the resolved absolute path (when found) to `rejectScriptExecutable` and `exec.CommandContext` so `cmd.Dir` can never hijack a bare executable name to run a binary in `spec.Dir`.
     - **`ExecSpec.Dir` validation**:
       - Add optional `WorkspaceRoot string` to `ExecSpec`. When `spec.Dir != ""`, verify that `spec.Dir` resolves to an existing directory (and when `spec.WorkspaceRoot != ""`, verify `ResolveContainedPath(spec.WorkspaceRoot, spec.Dir)` succeeds so `spec.Dir` cannot escape `spec.WorkspaceRoot`); also reject any `..` segment after a symlink in `spec.Dir` even when `exe` is a bare name!
  2. In `internal/ops/atomicwrite.go`:
     - **Symlink-destination refusal in `AtomicWrite` (`AtomicWriteFunc` / `AtomicWriteFile`)**: Before writing/renaming the temp file over `path`, inspect `os.Lstat(path)`; if `err == nil` and `info.Mode()&os.ModeSymlink != 0` (or `!info.Mode().IsRegular()`), refuse with a clear error before `os.Rename` so `AtomicWrite` never overwrites or traverses a symlink (or non-regular file) destination.
     - **Parent-directory `fsync` after `AtomicWrite` rename on POSIX**: After `os.Rename(tmpName, path)` succeeds, on non-Windows platforms (`runtime.GOOS != "windows"`), open the parent directory (`filepath.Dir(path)`) read-only and call `dir.Sync()` (closing the handle afterward; tolerating `EINVAL`/`ENOTSUP` where the underlying filesystem does not support directory `fsync` while surfacing real I/O errors), with a testable hook in `internal/ops/atomicwrite.go` so unit tests in `internal/ops/atomicwrite_test.go` can deterministically verify both symlink-destination refusal and parent-directory sync invocation.
  3. In `internal/ops/containment.go`:
     - In `ResolveContainedPath(root, candidate string)` / `walkResolve(start, rest string)`:
       - Reject Windows Alternate Data Streams (`:` in any path component of `rest` after stripping any leading volume name on Windows) on **all platforms** with `ErrPathEscape`.
       - Reject Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM0`..`COM9`, `LPT0`..`LPT9`, including superscript digits `\u00b9`, `\u00b2`, `\u00b3`, case-insensitively, with or without file extensions like `NUL.txt` or `con.tar.gz`, and components ending with a trailing `.` or space) in any candidate path component on **all platforms** with `ErrPathEscape`.
  4. Add unit tests in `internal/ops/exec_test.go`, `internal/ops/atomicwrite_test.go`, and `internal/ops/containment_test.go` covering stdout/stderr cap overflow (`ErrExecOutputTooLarge`), `PATH=.` bare-executable hijack rejection, `ExecSpec.Dir` containment/validation, `AtomicWrite` symlink-destination refusal and parent-directory `fsync` invocation, and Windows ADS (`file.txt:stream`) + reserved device names (`CON`, `NUL.txt`, `com1.log`, `lpt9`) in `ResolveContainedPath`.

### 4.5 Unit 5 (`217.005-T`): `A602872A` & `730C7684` — Atomic Template, Mirror, and Manifest Activation for Stage MCP Review Tool Grants and Orchestrator Backlogit Tool Narrowing

* **Options Considered**:
  * *Option A*: Edit `.github/agents/_stage.agent.md` and `.github/agents/_orchestrator.agent.md` inside one of the Go tasks. Rejected: violates P-004 `harness-surface` width isolation and D2 (`PREPARE -> VERIFY -> ACTIVATE`).
  * *Option B (Chosen)*: Isolate all template, installed-mirror, and `.gsd/harness-manifest.yaml` edits into a dedicated final task `217.005-T` (`harness-surface:none`) depending on `217.001-T`..`217.004-T`.
* **Chosen Direction**:
  1. **`templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` (`A602872A`)**:
     - In `templates/agents/_stage.agent.md.tmpl`, update line 6 `tools:` to include `gsd/review_record-result, gsd/review_recover-recording`:
       `tools: vscode, execute, read, agent, edit, search, todo, memory, gsd/review_record-result, gsd/review_recover-recording, {{BACKLOG_TOOLS_GUARDED}}`
     - In `.github/agents/_stage.agent.md`, add `gsd/review_record-result, gsd/review_recover-recording` to the frontmatter `tools:` list (and align its enumerated `backlogit/*` tools with `checkpoint.BacklogitToolDeclarations()`, keeping `backlogit_create_checkpoint` excluded).
  2. **`templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` (`730C7684`)**:
     - In `templates/agents/_orchestrator.agent.md.tmpl`, update line 6 `tools:` from `{{BACKLOG_TOOLS}}` to `{{BACKLOG_TOOLS_GUARDED}}`:
       `tools: vscode, execute, read, agent, edit, search, todo, memory, {{BACKLOG_TOOLS_GUARDED}}`
     - In `.github/agents/_orchestrator.agent.md`, replace `'backlogit/*'` in line 6 `tools:` with the exact enumerated `checkpoint.BacklogitToolDeclarations()` list (`backlogit/backlogit_abandon_checkpoint, ..., backlogit/backlogit_update_item`), eliminating the last `'backlogit/*'` wildcard across `.github/agents/` and `templates/agents/`.
  3. **`.gsd/harness-manifest.yaml`**:
     - Refresh the LF-normalized SHA-256 checksums (`git cat-file -p :<path>`) for `.github/agents/_stage.agent.md` and `.github/agents/_orchestrator.agent.md` in the same atomic commit.

## 5. Open Questions & Risks

* **None**. All 7 deferred-scope-expansion stash entries have clear, bounded contracts and zero unresolved operator decisions.
* **Plan Hardening Gate (P-006)**: Because this scope modifies security-critical path containment and subprocess execution (`internal/ops`), gate hold evaluation (`internal/gates`), concurrent review-manifest recording (`internal/ops/reviewrecord.go`), and manifest-tracked agent definitions (`.github/agents/_stage.agent.md`, `.github/agents/_orchestrator.agent.md`), `requires_plan_hardening: "yes"` is mandatory and will be satisfied in Step 3.
