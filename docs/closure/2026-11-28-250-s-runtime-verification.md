---
shipment_id: "250-S"
feature_id: "243-F"
surface: "cli"
verdict: "PASS"
last_code_affecting_head: "93fa7a04712e303f5538a98af151cd896916fbdd"
observed_revision: "93fa7a04712e303f5538a98af151cd896916fbdd"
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
