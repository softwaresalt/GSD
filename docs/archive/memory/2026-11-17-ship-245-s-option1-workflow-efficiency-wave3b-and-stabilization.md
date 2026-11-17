---
title: "Ship Session Memory: Shipment 245-S / Feature 238-F"
doc_type: memory
date: "2026-11-17"
shipment_id: "245-S"
feature_id: "238-F"
agent: "ship"
mode: "DARK_MODE_ACTIVE"
observed_revision: "b8d0de1c858ddffab6d8fd0f8fe52961eb38e992"
---

# Ship Session Memory: Shipment `245-S` / Feature `238-F`

## Execution Summary

* Claimed Shipment `245-S` on `feat/245-s`, verified `post_claim` baseline, and built the selective regression graph (`30` nodes).
* Executed all `12` tasks (`238.001-T`..`238.012-T`) under TDD RED -> GREEN within strict zero-overlap file budgets (`29` unique files) and per-task `leaf-diff` containment.
* Committed the `3` operator-authorized carry-forward files (`internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`, `scripts/convert-to-gsd.ps1`) in isolated commit `49ecbb0e4166c906d81195e84913ec5954c9db55` (`P-011`/`P-017`) after all `12` leaf tasks completed, and re-captured `.gsd/worktree-baseline.json`.
* Completed full local build, `go vet ./...`, `GOOS=linux go vet ./...`, full `go test ./...`, `verify-workspace` (`0` blockers, `0` warnings), `gate pre-review`, `gate line-endings`, multi-persona local review, and P-021 C2 follow-up captures (`FFB9DD27`, `D8F3F295`, `A5D46E9E`, `7F8514CC`).
* Remediated PR #110 Copilot review findings across 3 actionable rounds (`be89d67e`, `6a5eaead`, `dcaed6aa`) plus clean round 4 (`5941871719`) until `gsd gate copilot-review` returned `PASS` and all `6` GitHub CI checks passed.
* Merged PR #110 (`b8d0de1c858ddffab6d8fd0f8fe52961eb38e992`, two parents) and executed Step 5 post-merge operational closure under explicit per-closure operator confirmation (`Confirmed`) on `post-merge/238-f-option1-wave3b`.

## Key Learnings

* In Bash (`read -r -a`), unquoted `for seg in $rel` allows glob metacharacters (`cache[1]/tmp`) to match sibling directories (`cache1/`), and `read -r -a` stops at newlines (`\n`) — rejecting `\n`/`\r` before `IFS="/" read -r -a` closes both bypasses.
* On Windows Job Objects, calling `TerminateJobObject` is asynchronous; explicitly polling `QueryInformationJobObject(JobObjectBasicAccountingInformation)` for `ActiveProcesses == 0` and failing closed otherwise ensures descendant quiescence before returning a passing receipt.
* On Windows, testing inside a workspace-watched directory (`.bin/tmp` or `.proof-scratch`) can trigger transient file-watcher locks on `.gsd-assets.zip` during `deploy` rename tests; `$env:LOCALAPPDATA\Temp` avoids watcher interference.
