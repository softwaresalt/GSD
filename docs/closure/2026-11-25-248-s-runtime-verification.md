---
title: "248-S Runtime Verification"
description: "Pre-merge runtime validator evidence for Shipment 248-S / Feature 241-F"
date: "2026-11-25"
doc_type: runtime-verification
shipment_id: "248-S"
feature_id: "241-F"
observed_revision: "8eebee05aab3cb8173aa5ea2fc805b43aa96e1ac"
verdict: FAIL
documentation_audit: AUDIT_FOLLOWUPS
---

# Wave 2 Runtime Verification

The `observed_revision` field is immutable historical implementation evidence.
Current-HEAD readiness is carried by the mutable pull-request readiness block.

## Environment precheck

The CLI surface was verified with a Git-ignored scratch executable built from
`21bef44390ae81579bce6784e5d15d6c7dbacb2e` and repeated focused validation on
`8eebee05aab3cb8173aa5ea2fc805b43aa96e1ac` by
`go build` of `./cmd/gsd`. The executable starts and
`--help` exits successfully. No manual checkpoint applies.

## Validator evidence

| Probe | Expected | Observed |
|---|---|---|
| CLI help | exit 0 | exit 0 |
| `gsd gate dag-readiness --json` through `gsd format toon` | lossless structured payload and `>= 35%` byte reduction | exit 0; 631 bytes to 524 bytes (`16.96%` reduction) |
| live `.backlogit/stash.jsonl` through `gsd format toon` | lossless conversion and `>= 35%` byte reduction | exit 0; 660147 bytes to 660149 bytes (`-0.00%`); adaptive guard selected whole-document compact JSON because the 361-record stream is not fully uniform |
| live stash through `outputshape.ShapePure` | `len(shaped) <= len(raw)` and `<= 2,400` estimated tokens | raw 660147 bytes / 165037 tokens; shaped 9600 bytes / 2400 tokens; `never_expands=true`, `cap=true` |
| targeted TOON/outputshape/CLI suites | all pass | all pass, including race runs for `internal/outputshape` |
| `go test -count=1 ./...` | exit 0 | exit 1 from pre-existing operator-owned configuration posture and startup-script assertions; changed `toon`, `outputshape`, and `cli` packages passed |
| `go vet ./...` | exit 0 | exit 0 |
| workspace verification | zero blockers | zero blockers; 0 exit |
| gate check / pre-review / line endings | all pass | all pass; no findings, LF-only, 0 BOM |

`--json` versus `--format json` was byte-identical for dag-readiness,
pipeline-topology, harness resolve, and checkpoint scan. The pre-review payload
contains volatile assembled-time data, while test-graph selection is blocked by
an operator-owned untracked nested repository. These
environmental comparisons do not override the frozen contract tests, which pass.

## Verdict

The Wave 2 CLI starts, JSON contracts are preserved in the frozen tests, and the
output shaper satisfies the hard cap and never-expands invariant. Runtime
verification is `FAIL` because the requested live-payload `>= 35%` byte/token
reduction was not achieved for the current irregular stash corpus or its
dag-readiness payload. No unsupported automation was claimed.

## Documentation consistency audit

The mandatory shipment audit was applied to the Stage plan/review, shipment and
task records, and this runtime record using a temporary-index candidate tree.
Observed audit basis: candidate tree
`26bfe55622959314e637a37f8993c56812421261` over base
`b73525d3094b63bd1b5c7c5a7f71de44a843d23f`. All backlog lifecycle findings were
resolved in that base. The recorded outcome is `AUDIT_FOLLOWUPS` because the
Stage-owned 13-versus-9 compound-reference count discrepancy is outside Ship's
authorized implementation scope. Deferred entry `C6FDC6F9` is the follow-up
identity; no duplicate entry was created.

## Monitoring and rollback

Owner: Ship / repository operator. Validation window: CI plus merge-time CLI
smoke checks. Healthy signals are successful CLI starts, byte-identical JSON
contracts, and bounded shaped output. Roll back Wave 2 commits if JSON consumers
fail to parse output, exit-code behavior changes, or an unbounded output
expansion is observed.
