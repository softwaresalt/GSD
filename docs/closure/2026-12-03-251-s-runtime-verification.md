---
shipment_id: "251-S"
feature_id: "244-F"
observed_revision: "c93e15d69dd1c05f9259a339ea99cfc2fae1f862"
validation_status: "PASS"
minimum_verdict: "PASS"
schema_version: "1.0.0"
---

# 251-S Runtime Verification

Shipment `251-S` adds CLI installation and bootstrap behavior. The runtime
manifest declares the `cli-help` command probe as required.

## Probe evidence

| Probe | Command | Observed result |
| --- | --- | --- |
| `cli-help` | `.gsd\runtime\tmp\cand-bin\gsd.exe --help` | Exit 0 at observed revision `c93e15d69dd1c05f9259a339ea99cfc2fae1f862` |
| Workspace verification | `.gsd\runtime\tmp\cand-bin\gsd.exe verify-workspace --workspace . --gsd-home . --json` | Exit 0 with 0 blockers and 0 warnings |
| Build | `go build ./...` | Exit 0 after the C1 Copilot review fix |
| Phase 1 CI | GitHub Actions CI on PR `#124` | Green at immutable head `c93e15d69dd1c05f9259a339ea99cfc2fae1f862` |

The required probe met the configured minimum verdict `PASS`. No manual
checkpoint is declared for the CLI surface. The Git-ignored candidate binary is
an operator-local validation artifact and is not committed.

## Releasability

Status is `READY_WITH_CONDITIONS`. Release remains contingent on the final
current-HEAD CI, P-014/P-018 gates, and two-parent merge strategy. Stage-owned
metadata and operator-accepted residual-risk disclosures remain visible as
follow-ups; they do not change the validated CLI probe result.

