---
title: "Runtime Verification: Shipment 245-S / Feature 238-F"
shipment_id: 245-S
feature_id: 238-F
pr_number: 110
merge_commit_sha: b8d0de1c858ddffab6d8fd0f8fe52961eb38e992
verdict: PASS
date: "2026-11-17"
surface: cli
adapter: command
---

# Runtime Verification Report: Shipment 245-S (`238-F`)

* **Verdict**: `PASS`
* **Target**: `gsd` CLI & workspace harness (`main` @ `b8d0de1c858ddffab6d8fd0f8fe52961eb38e992`)
* **Surface / Adapter**: `cli` / `command` (per `.gsd/workspace-profile.yaml` `runtime_validation.validator_manifest`)

## Probes Executed

1. `go run ./cmd/gsd --help`
   * **Expected**: Exits `0` and prints CLI usage without import, packaging, or option-parsing errors.
   * **Observed**: Exited `0` and printed full command usage.
2. `.\.bin\gsd.exe version --no-update-check`
   * **Expected**: Exits `0` and prints `1.6.0`.
   * **Observed**: Exited `0`, printed `1.6.0`.
3. `.\.bin\gsd.exe gate pipeline-topology --mode agent --shipment 245-S --phase lifecycle --json`
   * **Expected**: Exits `0` with `status: "pass"` and `WORKTREE_CLEAN`.
   * **Observed**: Exited `0`, `status: "pass"`, `WORKTREE_CLEAN`.
4. Pre-merge & post-fix verification on PR #110 (`dcaed6aa4b80b66cfa830bf52c4210afd7937096`):
   * `go build ./...` (`PASS`), `go vet ./...` (`PASS`), `GOOS=linux go vet ./...` (`PASS`), `go test ./...` (`PASS`), GitHub CI `test` + `markdownlint` + `pipeline-topology (ambient)` + `copilot-review (P-018)` + `ci gate` (`PASS`).

## Invariants Preserved

* `gsd` CLI starts cleanly with no packaging or import regressions.
* Pre-push temp containment, strict changed-files discovery, docs-only check, line-ending preflight, OS lock retry/CAS pre-state, deploy URL/redirect bounds, R1 phase spans, R6/R19 classifier/token store, and R4 verification runner all pass automated and runtime verification.
