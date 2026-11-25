---
title: "Windows detached cascade close can stall Git ancestry through consoleless process lineage"
problem_type: subprocess-runtime-failure
category: cascade-close-runtime-learning
root_cause: "Operator-observed Windows reproduction: a DETACHED_PROCESS supervisor gave backlogit and its Git for Windows descendants no console handle, and that detached run exhausted backlogit's 10-second member-evidence lineage deadline while the same ancestry command completed immediately in an attached console. The later successful retry also pre-wrote the commit graph, so the evidence is a high-confidence substrate diagnosis with a confounded remediation pair, not an isolated controlled benchmark."
resolution_type: process-and-runtime
severity: high
component: "shipment cascade-close / detach_windows.go / Git for Windows lineage"
related_pr: 120
related_shipment: 248-S
related_feature: 241-F
source: "checkpoint-20261125-092947.json and docs/closure/evidence/248-S-241-F-close-evidence.json"
doc_type: learning
tags:
  - windows
  - cascade-close
  - detached-process
  - git-lineage
  - commit-graph
  - attached-supervision
---

# Windows detached cascade close can stall Git ancestry

## Problem

Shipment `248-S` selected the authorized `CASCADE` path, but a detached Windows
mutating close exited `6` after the backlogit member-evidence ancestry check
hit its internal 10-second deadline. The same `git merge-base --is-ancestor`
probe completed in approximately `192ms` from an attached PowerShell console.
No backlog mutation occurred.

## Root cause

The detached supervisor used `DETACHED_PROCESS`, so Git for Windows inherited a
consoleless process lineage. In the observed run, console-handle
initialization is the leading diagnosis for the 10-second lineage timeout;
the successful retry combined attached execution with a pre-written commit
graph, so this is not a controlled one-variable experiment. Treating the
timeout as a backlog-invariants failure would still misdiagnose the observable
process condition.

## Remediation

Before the next close:

1. Run `git commit-graph write --reachable` so generation-number ancestry is
   available in constant-time lookup.
2. Re-run `cascade-close --classify-only --replace-pre-close` under explicit
   destructive-operation approval when an earlier evidence record is being
   superseded.
3. Run the mutating close attached with
   `--caller-wait` at least 600 seconds greater than `--timeout`; never add
   `--detach` for this remediation mode.
4. Require exit `0` and `postcondition_verdict: "pass"` before reconciliation.

For Shipment `248-S`, this sequence completed successfully with an attached
`--timeout 1800 --caller-wait 2400` invocation.

## Follow-up

The Wave 3 `close-bundle` work should remove the Windows-specific operator
recovery from the normal path: pre-write the commit graph, supervise the close
on an attached lineage where required, and preserve the same classify, evidence,
postcondition, P-015, and P-007 gates. The capture is `74AF1E14`.
