---
shipment_id: "249-S"
feature_id: "242-F"
surface: "cli"
verdict: "PASS_WITH_FOLLOW_UP"
last_code_affecting_head: "379703db7c2fafc602b94808963df32e77d9a42e"
observed_revision: "379703db7c2fafc602b94808963df32e77d9a42e"
adapter: "command"
---

# 249-S Runtime Verification

## Scope

Shipment `249-S` changes the `gsd` CLI, session leases, topology gates, workflow
composites, and in-branch closure behavior. The CLI command adapter from
`runtime_validation.validator_manifest` was used.

## Environment prechecks

- The shipment semantic branch was `feat/session-lease-and-workflow-composites`.
- The active lease was `ship-249-S-dark-resume`.
- `go build -o ./.bin/gsd.exe ./cmd/gsd` completed successfully.
- No active or blocking checkpoint anomaly was present.

## Validator evidence

| Probe | Expected | Observed |
| --- | --- | --- |
| `go build ./...` | Exit 0 | Exit 0 |
| `go vet ./...` | Exit 0 | Exit 0 |
| `go test -count=1 ./internal/gates/... ./internal/shipmentclose/...` | Exit 0 | Exit 0 |
| `./.bin/gsd.exe --help` | CLI starts and prints help | PASS |
| Lifecycle topology gate for `249-S` in Phase 1 | `status: pass` | PASS |
| `verify-workspace --workspace . --json` | 0 blockers, 0 warnings | PASS |
| `gate line-endings --base main --json` | 0 findings | PASS |
| Atomic replacement regression | Safe retry; symlink/hardlink refusal retained | PASS ×10 |
| Historical telemetry decoding | Reader environment cannot relabel persisted epochs | PASS |
| Build-feature task completion | Code tasks pass leaf snapshot, owned paths, and runner | PASS |
| Post-commit receipts | Baseline File Budget and all committed paths remain bounded | PASS |
| Configured pre-PR runner | Exact fixed-argv workspace test command executes | PASS |
| Completed-work compaction | Fresh closed memory is selected; unresolved closure is excluded | PASS |

The final delta review over the three remaining P1 fixes returned `P0=0, P1=0`.

## Follow-up risks

- `F470BE58`: the Windows-hosted full suite reports the out-of-scope Darwin alias
  fixture failure. Linux CI is authoritative for the GitHub Actions confirmation.
- `CC5A1C6C`: active recurrence for the locally installed `golangci-lint`
  failing to read Go export-data version 5. Historical `8F30C7A9` is archived.
- `3F38AFD8`, `C0429682`, `E33290C9`: historical capture-only problem records
  for the original three P1s. Their code resolutions are evidenced on this
  branch; the entries remain active solely as Stage-owned lifecycle records and
  do not assert an open code defect.
- `D116A777`: historical closure artifact `170-S` still produces a `DOC-01`
  Stage-owned data-currency finding.
- `774EA549`: Stage remediated MD041 in
  `7381e28d034265c1f6097b0ce9e2714705599cf8`; the capture remains active only
  for Stage administrative disposition, not as an open markdown defect.

These follow-ups do not change the CLI verifier result. The verdict is
`PASS_WITH_FOLLOW_UP`; final merge readiness still requires green GitHub Actions
and the P-014/P-018 gates for the PR's current `HEAD`.

The `observed_revision` and `last_code_affecting_head` fields are immutable
historical evidence; mutable current-`HEAD` readiness belongs to the PR body.

## Operational handoff

- Monitoring: CLI smoke test, `verify-workspace`, topology gate, and targeted
  closure package regressions.
- Rollback: revert the merged two-parent `249-S` merge commit.
- Owner: Ship/operator.
- Validation window: current PR CI plus the first full `main` CI run after merge.
