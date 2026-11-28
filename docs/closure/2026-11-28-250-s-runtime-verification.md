---
shipment_id: "250-S"
feature_id: "243-F"
surface: "cli"
verdict: "PASS_WITH_FOLLOW_UP"
last_code_affecting_head: "c1340800c9ec3cd7d77867f8f6dc779d57dc5995"
observed_revision: "c1340800c9ec3cd7d77867f8f6dc779d57dc5995"
adapter: "command"
---

# 250-S Runtime Verification

## Scope

Shipment `250-S` changes the `gsd` CLI and related workflow, deploy, startup
script, schema, and review surfaces. The configured CLI adapter is the validator.

## Validator evidence

| Probe | Expected | Observed |
| --- | --- | --- |
| `go build -o gsd.exe ./cmd/gsd` | Exit 0 | Phase 1 PASS |
| `go test ./...` | Exit 0 | Phase 1 PASS |
| `./.bin/gsd.exe --help` | CLI starts and prints help | PASS |
| `gsd workflow pre-pr --linux-ci` | Exit 0 | Phase 1 PASS |
| `close-bundle` | CASCADE, VERIFIED, postcondition pass | PASS |
| P1 local review-fix delta | Targeted packages and source gates pass | PASS |
| Pinned `golangci-lint` run | Exit 0 with linter-built Go toolchain | PASS |
| CI SkillC failure projection | JSON failure body contains task and errors | PASS |
| Copilot C1 fixes | Schema consumers selected; harvest command includes repo | PASS |
| Copilot round 2 | Role routes, anchor docs, and Tier 1 effort synchronized | PASS |
| Copilot round 3 | Complete-scope escape retrieval and no-fit fallback documented | PASS |
| Required local Linux guest | WSL2 or Docker runtime executes `go test -race` | UNAVAILABLE; GitHub Actions Linux evidence required |
| Reconcile post-mode | All manifest members archived; 0 deletions | PASS |

## Operational handoff

- Monitoring: `gsd verify-workspace`, CLI help smoke, topology, closure evidence,
  Linux parity, and first `main` CI after merge.
- Rollback: revert the final two-parent merge commit if a required invariant
  regresses.
- Owner: Ship/operator.
- Validation window: current PR CI, P-014/P-018 gates, merge, and first full
  `main` CI run.

The observed revision is immutable historical evidence. Current-HEAD readiness
belongs to mutable PR `#123` evidence and is not claimed in this file.

No local WSL2 or Docker guest is installed in this operator environment. The
verifier therefore records `ISOLATED_LINUX_UNAVAILABLE` and requires green
GitHub Actions Linux checks for the current PR head before merge readiness.
