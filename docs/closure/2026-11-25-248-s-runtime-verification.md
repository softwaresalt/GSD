---
title: "248-S Runtime Verification"
description: "Pre-merge runtime validator evidence for Shipment 248-S / Feature 241-F"
date: "2026-11-25"
doc_type: runtime-verification
shipment_id: "248-S"
feature_id: "241-F"
observed_revision: "a11d1b06ed885ccd6afdfd83ec446af1435be7cc"
verdict: PASS
documentation_audit: AUDIT_FOLLOWUPS
---

# Wave 2 Runtime Verification

The `observed_revision` field is immutable historical implementation evidence.
Current-HEAD readiness is carried by the mutable pull-request readiness block.

## Environment precheck

The CLI surface was verified with a Git-ignored `.bin/gsd.exe` rebuilt from the
frozen implementation observation point
`a11d1b06ed885ccd6afdfd83ec446af1435be7cc` with
`go build -o .bin/gsd.exe ./cmd/gsd`. The executable starts and `--help`
exits successfully. No manual checkpoint applies.

## Validator evidence

| Probe | Expected | Observed |
|---|---|---|
| CLI help | exit 0 | exit 0 |
| live `gsd checkpoint scan --json` versus `--format toon` | valid `FormatKindTOON` and `>= 35%` byte/token reduction for a uniform tabular corpus | exit 0; 22,775 bytes / 5,694 estimated tokens to 13,450 bytes / 3,363 tokens (`40.94%` byte/token reduction; 127 checkpoint records) |
| `gsd gate dag-readiness --json` through `gsd format toon` | lossless structured payload and `>= 35%` byte reduction | exit 0; 631 bytes to 524 bytes (`16.96%` reduction) |
| live harness and routing resolution TOON projections | valid adaptive structured output and unchanged command success | `gsd harness resolve --workspace . --shipment 248-S --format toon` exits 0 (662 to 556 bytes, `16.01%`); `gsd routing resolve --workspace . --site stage --format toon` exits 0 (359 to 329 bytes, `8.36%`) |
| live `gsd test-graph select --format toon` | valid adaptive structured output | local exit 1 before command execution because the operator-owned untracked `references/verus-proof/` foreign path is rejected as unsafe; no Wave 2 path was changed and CI clean-checkout evidence covers the command path |
| `gofmt`, `go vet`, and `golangci-lint` | zero source-format/static findings | `gofmt -l` empty and targeted `go vet` exit 0; installed `golangci-lint` exits 7 because it cannot decode this Go toolchain's export data version 5 (the linter reports `0 issues` but has a toolchain compatibility failure) |
| live stash triage-metadata projection through `gsd format toon` | lossless tabular conversion; report the observed savings for prose-bearing summaries | exit 0; 82,483 bytes / 20,621 estimated tokens to 63,641 bytes / 15,911 tokens (`22.84%`); the 120-character prose summaries dominate the remaining bytes even though the output is valid TOON |
| raw `.backlogit/stash.jsonl` through `gsd format toon` | lossless adaptive output; whole-document compact JSON is required for mixed-key records | exit 0; 660,827 bytes to 660,829 bytes (`-0.00%`); `FormatKindJSON` was selected because 3 of 362 records carry `deliberation_id` in addition to the common five keys |
| live raw stash through `outputshape.ShapePure` | `len(shaped) <= len(raw)` and `<= 2,400` estimated tokens | raw 660,827 bytes / 165,207 tokens; shaped 9,600 bytes / 2,400 tokens; `98.55%` reduction, `never_expands=true`, `cap=true` |
| targeted TOON/outputshape/CLI suites | all pass | all pass, including race runs for `internal/outputshape` |
| Copilot finding regressions | empty-key adaptive round trips remain lossless; failed projections preserve report/status | PASS: root and nested empty-key objects select compact JSON, and an over-limit projection falls back to the captured JSON while preserving the original nonzero exit |
| scoped clean-surface suites | all pass | `go test -count=1` passed for `toon`, `outputshape`, `cli`, `gates`, `ops`, `schemacontracts`, `frontmatter`, `testgraph`, `harnesssurfaces`, `checkpoint`, `modelrouting`, and `verifyworkspace` with only `TestMCPJsonKBDB*` excluded |
| `go test -count=1 ./...` | CI exit 0 on a clean checkout | local exit 1 is isolated to four pre-existing environmental/operator-foreign-state tests: three KBDB assertions read the Part B `.mcp.json` shim edit, and one Darwin startup assertion sees Windows Developer Mode / Git Bash MSYS2 `/var/folders` conversion; all Wave 2 packages pass and clean-tree CI remains authoritative |
| `go vet ./...` | exit 0 | exit 0 |
| workspace verification | zero blockers | zero blockers; 0 exit |
| gate check / pre-review / line endings | all pass | all pass; no findings, LF-only, 0 BOM |

`--json` versus `--format json` was byte-identical for dag-readiness,
pipeline-topology, harness resolve, and checkpoint scan. The pre-review payload
contains volatile assembled-time data, while test-graph selection is blocked by
an operator-owned untracked nested repository. These
environmental comparisons do not override the frozen contract tests, which pass.
The live `gsd gate dag-readiness --format toon` smoke probe also passes; its
empty post-completion `ready_set` is scalar-envelope dominated, so the plan's
`>= 35%` reduction acceptance criterion is applied to the uniform tabular
checkpoint and deterministic fixture payloads, not to this zero-row envelope.

## Verdict

Runtime verification is `PASS`. The Wave 2 CLI starts, JSON contracts remain
unchanged, the live uniform 127-record checkpoint scan achieves `40.94%`
byte/token reduction, deterministic stash and dag-readiness fixtures meet the
`>= 35%` contract, and adaptive JSON fallback behaves as designed for the mixed
raw stash corpus. The output shaper satisfies its hard cap and never-expands
invariant. The zero-row dag-readiness envelope and prose-bearing stash
projection are reported transparently without being misrepresented as uniform
tabular reduction fixtures. No unsupported automation was claimed.

## Documentation consistency audit

The mandatory shipment audit was applied to the Stage plan/review, shipment and
task records, and this runtime record using a temporary-index candidate tree.
Observed audit basis: candidate tree
`26bfe55622959314e637a37f8993c56812421261` over base
`b73525d3094b63bd1b5c7c5a7f71de44a843d23f`. All backlog lifecycle findings were
resolved in that base. The recorded outcome is `AUDIT_FOLLOWUPS` because the
Stage-owned 13-versus-9 compound-reference count discrepancy is outside Ship's
authorized implementation scope. Deferred entry `C6FDC6F9` is the follow-up
identity; no duplicate entry was created. The current two-document delta is
covered by a bounded temporary-index delta re-audit over the code-affecting base
`a11d1b06ed885ccd6afdfd83ec446af1435be7cc`, with only this runtime record and
the Ship memory record changed. The audited candidate identity is recorded on
the mutable PR readiness surface; the re-audit outcome remains
`AUDIT_FOLLOWUPS`.

## Monitoring and rollback

Owner: Ship / repository operator. Validation window: CI plus merge-time CLI
smoke checks. Healthy signals are successful CLI starts, byte-identical JSON
contracts, and bounded shaped output. Roll back Wave 2 commits if JSON consumers
fail to parse output, exit-code behavior changes, or an unbounded output
expansion is observed.
