---
title: "246-S Runtime Verification"
description: "Pre-merge runtime validator evidence for Shipment 246-S / Feature 239-F"
date: "2026-11-22"
doc_type: runtime-verification
shipment_id: "246-S"
feature_id: "239-F"
observed_revision: "1f8651937a08e20ac111dae7626ef1a54ef82a10"
verdict: PASS_WITH_FOLLOW_UP
---

# 246-S Runtime Verification

## Runtime Surface

- Surface: `cli`
- Adapter: `command`
- Change context: startup-script containment, review-lock publication, validation
  behavior, and plan-harden/manifest integrity.
- Required invariant: the GSD CLI builds and starts without option or import
  failures.

## Validator Evidence

| Probe | Expected | Observed |
|---|---|---|
| `go build -o .bin/gsd.exe ./cmd/gsd` in a clean candidate snapshot | Exit 0 and build `.bin/gsd.exe` | PASS, exit 0 |
| `.\\.bin\\gsd.exe --help` in the same snapshot | Usage renders and exit is 0 | PASS, exit 0 |
| `gsd gate line-endings --base main --json` | No newline/BOM violations | PASS; 30 files scanned, zero findings |
| `gsd verify-workspace --workspace . --json` | No blockers and no checksum drift | PASS; zero blockers and zero checksum drift |
| `gsd gate pre-review --base main --json` | No shipment-owned findings | PASS for shipment-owned surfaces; one asserted historical `DOC-01` fixture remains in `docs/closure/170-S-162-F-post-merge-closure.md` and is not modified by 246-S |
| Candidate snapshot `go test -count=1 ./...` | Full suite passes | PARTIAL on the Windows host: shipment-targeted tests passed; unrelated native-Windows deploy rename failures, KBDB stdio EOF, and temp-path `NAME_MAX` failures remain. Ubuntu CI is required for the Linux execution record. |

## Manual Checkpoints

- Stock macOS `/bin/bash` and BSD `stat` execution could not be exercised on the
  native Windows host.
- Native Windows review-lock execution passed:
  `go test -v -count=1 -run TestAcquireOSLockFileWindows ./internal/ops`.
- Cross-platform Linux/Darwin build and vet checks for the lock slice passed.

## Follow-Ups

- Validate stock macOS Bash 3.2 and BSD `stat` behavior in CI/runtime verification.
- Confirm the Ubuntu `test` job is green for the cross-platform suites.
- Local-review residual risk remains for low-confidence startup edge cases; no P0/P1 remains.
- Deferred entries carried separately: `9916EA4C`, `657E396F`, and `82469288`.

## Releasability Handoff

- Runtime verdict: `PASS_WITH_FOLLOW_UP`
- Minimum CLI release invariant: satisfied
- Rollback trigger: CLI help/build smoke regression or startup containment refusal
  regression.
- Rollback procedure: revert the merge commit and redeploy the previous release
  artifact.
- Monitoring/validation window: CI plus one normal operator startup cycle on
  Windows and macOS.
- Owner: Ship/operator
