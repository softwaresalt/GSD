# Runtime Verification and Gate Evidence — 242-S (235-F)

This record captures the implementation-phase runtime verification and validator
evidence for shipment `242-S` (feature `235-F`, `Wave 2 (Option 4): Workflow
Efficiency Write-Boundary Producer Contract (EF9402A4 R12/R14/R5) and Gate,
Checkpoint & Review-Recorder Hardening`). It is not the post-merge closure
artifact.

## Revisions

* `last_code_affecting_head`: `af0aa776767c0d4ad224519fed33e1ffe489dea5`
* Latest documentation update commit before this record: `da3b1c57513abda97541061a2d6a706f235001bc` (`235.010-T`)
* Branch: `feat/wave-2-option-4-workflow-efficiency-write-bounda`

The commit that adds this file is never named inside this file; the PR body
`## Local Review Readiness` block carries the current reviewed HEAD.

## Task Commits (`235.001-T`..`235.010-T`)

| Task | Commit | Summary |
|---|---|---|
| `235.001-T` (`U1`) | `248c6f9efb53a2cb3c550ed6e15ca0a097f08861` | `ManagedTextClass`, `ClassifyManagedTextForPath`, `NormalizeManagedTextBytesForPath`, `AtomicWriteManagedText` |
| `235.002-T` (`U2`) | `4a2da32849dfa3e9535d7f62b1d0d6c740e554a2`, `c6cd8e5a9816b2760d84f35a6cda19a63f1deb7e` | `ClassifyManagedTextPath`, `lone_cr_count`, `missing_eof_newline_count`, `elapsed_ms`, `scanned_count`, `runGateLineEndings` CLI exit/output |
| `235.003-T` (`U3`) | `2c6a768b1a4b1e01a4d7e482e733351039108aea` | `PartitionLeafBaselineState` (`15` tracked + `59` untracked + `211.015-T` counterexample), `writeWorktreeBaseline` via `AtomicWriteManagedText` |
| `235.004-T` (`U4`) | `823303c8f093daf41a5f187814bedcb73b64d20f`, `af0aa776767c0d4ad224519fed33e1ffe489dea5` | `ErrReadContainedOversized`, `InspectRegularSingleLinkFile`, `ReadContainedReviewFile` (`os.OpenRoot` per-segment no-follow + non-blocking Unix leaf open) |
| `235.005-T` (`U5`) | `d089aa58ddfb932019aaf415df08419861290b98` | `VerifyAuditFileSingleLink` wired into `appendAuditJSONL` (`nlink > 1` hard-link refusal) |
| `235.006-T` (`U6`) | `e3de8e94ebadb8b7d6f32fbcbcb786ed38a60c36` | `ReadContainedReviewSurface`, `ReadReviewManifest`/`prepareRecording`/`RecoverReviewRecording`/`recordInPlaceReviewResult`/`resolveReviewDocLayout`, `R12` forward normalization |
| `235.007-T` (`U7`) | `0cc15e6f0de9de9b6b9c2f7a1f5c18c13bec904d` | `ReadAllowedArtifactBodyFile` (lexical `lexRel` allowlist), `readBounded(workspaceRoot, p)` |
| `235.008-T` (`U8`) | `45b449f8ec8441a69be1805715ef053a41f8178d` | `VerifyCheckpointUnchangedBeforeResolve`, `AutoFinalizeCheckpointWithCAS` & `VerifyCheckpointTerminalCondition` containment reads + Case (b) `baseRef` check |
| `235.009-T` (`U9`) | `02363670aa24fcf89ec99cbe01fc1444374d19de`, `cf5f61c6d4821f9f41b02dd9e145db8f25cc0775` | `ComputeSameHeadStateFingerprint`, `VerifySameHeadReviewStateFreshness`, full 4-connection multi-page post-pagination re-check, `gates_test.go` fixture order |
| `235.010-T` (`U10`) | `da3b1c57513abda97541061a2d6a706f235001bc` | Reconciled `docs/copilot-review-gate.md` (`--operator-reason`, `DISABLED`, `AUDIT_FAILED`, `.jsonl`, `712B7D3C`, `587D82C1`, `9749EC1C`) |

## Verification Gate Results (Observed at `af0aa776767c0d4ad224519fed33e1ffe489dea5`)

* **Binary build**: `go build -o .\.bin\gsd.exe ./cmd/gsd` — exit `0`.
* **Modified & related package tests (`go test -p 1 -count=1`)**:
  - `./cmd/gsd`: PASS (`0.367s`)
  - `./internal/ops`: PASS (`32.519s`, all U1/U4/U6/U7 tests including `containment_test.go`, `reviewrecord_test.go`, `reviewops_test.go`, `reviewconsumers_test.go`)
  - `./internal/checkpoint`: PASS (`32.129s`, all U8 tests including `finalize_test.go`)
  - `./internal/cli`: PASS (`167.158s`, all CLI tests)
  - `./internal/gates`: all `242-S` U2/U3/U5/U9 tests PASS (`line_endings_test.go`, `leaf_diff_test.go`, `force_audit_test.go`, `copilot_review_test.go`, `gates_test.go`); `TestGolangCILintConfig_V2SchemaAndReferencesExclusion` failed only on Windows host checkout due to `core.autocrlf` smudging `.golangci.yml` on disk (`i/lf w/crlf` in `git ls-files --eol .golangci.yml`).
  - Remaining `./internal/...` packages (`18` packages): PASS; `internal/deploy` failed `4` tests on this Windows host with `Access is denied` renaming `.gsd-assets.zip` (unrelated to `242-S`; `AtomicWriteFile` and `renameWithWindowsRetry` were unmodified).
* **`go vet`**:
  - `go vet ./...` (Windows): exit `0`, `0` warnings.
  - `GOOS=linux go vet ./...` (Linux): exit `0`, `0` warnings.
* **`golangci-lint` (`GOTOOLCHAIN=go1.27.0`, `--concurrency 1`)**:
  - Windows (`./internal/ops/... ./internal/gates/... ./internal/checkpoint/... ./internal/cli/...`): `0 issues.`
  - `GOOS=linux` (`./internal/ops/... ./internal/gates/... ./internal/checkpoint/... ./internal/cli/...`): `0 issues.`
* **`gsd verify-workspace --workspace . --json`**: exit `0`, `blockers: []`, `warnings: []`, `unresolved: []`.
* **`gsd gate pre-review --base main --json`**: `ART-01: 0`, `ART-02: 0`, `PAR-01: 0`; `DOC-01`: `0` findings on `242-S` files (`1` pre-existing repo finding on historical `docs/closure/170-S-162-F-post-merge-closure.md`).
* **`gsd gate line-endings`**:
  - `--path cmd --path internal --path docs --json`: exit `0`, `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `missing_eof_newline_count: 0`, `elapsed_ms: 2385`, `scanned_count: 841`.
  - Unscoped `--json`: `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `elapsed_ms: 5847`, `scanned_count: 1806`; `missing_eof_newline_count: 11` strictly from `.backlogit/archive/235-F.md` and `235.001-T.md`..`235.010-T.md` written by external `backlogit.exe` (cross-producer `R12` rollout remains tracked in active `EF9402A4`).
* **`markdownlint-cli2`**: `0 issues` on `docs/copilot-review-gate.md`, `docs/closure/runtime-verification-242-s-2026-11-15.md`, and `docs/memory/2026-11-15/2026-11-15-ship-242-s-option4-workflow-efficiency-and-gate-hardening.md`.
