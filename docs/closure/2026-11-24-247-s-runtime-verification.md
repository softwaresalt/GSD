---
title: "247-S Runtime Verification"
doc_type: runtime-verification
shipment_id: "247-S"
feature_id: "240-F"
pr_number: 117
merge_commit_sha: "8754d64221de381337158b13de7edced8d3fddd0"
verdict: PASS
verified_at: "2026-11-24T03:15:00Z"
runtime_surfaces:
  - cli
---

# 247-S Runtime Verification

## Validator Evidence

- Surface: `cli`
- Adapter: `command`
- Expected signal: the GSD command exits successfully and prints CLI help.
- Probe: `go run ./cmd/gsd --help`
- Observed: exit `0`; the CLI listed the installed gate, shipment, telemetry,
  harness, routing, operation, checkpoint, and evaluation commands, including
  the new efficiency gate commands.
- Build probe: `go build ./...`
- Observed: exit `0`.
- Four-runtime producer probe:
  `GSD_REQUIRE_R12_RUNTIMES=1 go test -v -count=1 -run
  TestR12CrossRuntimeProducerParity ./internal/ops`
- Observed: exit `0`; `executed_runtimes=Go,PowerShell,Python,Node`; all
  executed Windows-host fixtures passed. POSIX-only ancestor-swap subtests
  remained explicitly skipped on Windows.
- Six gate subcommands:
  `go test -v -count=1 -run
  "TestEfficiencyGatesCLI|TestReviewGovernanceTrustedBootstrap" ./internal/cli`
- Observed: exit `0`; cadence, suite-governance, provenance, capability-reuse,
  progress, and review-governance paths all passed their exit-code and refusal
  assertions.
- Live capability trace:
  `go test -v -count=1 -run
  "TestReferenceWorkloadCapabilityReuseCoverage|TestEvaluateRolloutBenchmark"
  ./internal/eval/benchmark`
- Observed: exit `0`; zero duplicate live probes for reused generations and zero
  automatic quality-gate bypasses.
- Sleep/accounting probe:
  `go test -v -count=1 -run TestSleepInhibitionAndSuspensionAccounting ./internal/ops`
- Observed: exit `0`.
- Measured paired benchmark:
  `go run .bin/tmp/247-runtime-probe.go`, five paired baseline/candidate
  iterations over line-ending, review-governance, ACK, and capability reuse.
- Baseline: `P50=44368ms`, `P95=45057ms`.
- Candidate: `P50=44103ms`, `P95=44252ms`.
- Candidate overhead: `0`; provisional limit: `5%`; pass.
- C1 defect recall: baseline `3`, candidate `3`; pass.
- Automatic gate bypass count: `0`.
- Immutable structured evidence:
  `docs/closure/evidence/247-S-240-F-runtime-probes.json`; the evidence includes
  the bounded probe program and states the runner's exported aggregate sample
  contract.

## Invariants

- The merged CLI starts without import, packaging, or option-parsing failures.
- The six new workflow-efficiency gate commands remain discoverable.
- Workspace-local execution requires no unsupported runtime prerequisite.

## Manual Checkpoints

None required.

## Blocked Prerequisites

None.

## Verdict

`PASS`. The required CLI runtime surface behaved as specified, with measured
benchmark, cross-runtime, gate-subcommand, capability-trace, and sleep/runtime
evidence attached.

## Follow-up

No runtime follow-up is required. Deferred product and governance follow-ups
remain tracked separately in the shipment closure audit.
