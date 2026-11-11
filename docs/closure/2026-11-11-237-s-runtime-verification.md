---
title: "237-S CLI runtime verification and pre-merge handoff"
doc_type: verification
shipment_id: "237-S"
feature_id: "230-F"
date: "2026-11-11"
last_code_affecting_head: "b84d4fbf8daac22bfa9b2c09f4e89b12f8a67f9f"
verification_status: "PASS_WITH_FOLLOW_UP"
documentation_audit: "AUDIT_FINDINGS_RESOLVED"
---

# 237-S runtime verification

## Scope and evidence

Observed implementation revision:
`b84d4fbf8daac22bfa9b2c09f4e89b12f8a67f9f`.
This is immutable implementation evidence, not a current PR readiness claim.
The mutable PR body owns current-HEAD readiness.

Tasks `230.001-T`, `230.002-T`, and `230.003-T` are done. Feature
`230-F` and shipment `237-S` remain active pending merge and closure.
Original harness and completion evidence is published in
`.backlogit/logs/230.001-T.jsonl`, `.backlogit/logs/230.002-T.jsonl`,
and `.backlogit/logs/230.003-T.jsonl`.

## Validator evidence

The workspace profile declares no structured `runtime_validation` contract;
the affected surface is inferred as CLI, with the command adapter.
The rebuilt `.bin/gsd.exe` is the tested runtime. No browser, service,
deployment, data migration, or human-only checkpoint applies.

| Probe | Result |
|---|---|
| `go build -o .\.bin\gsd.exe ./cmd/gsd` | PASS |
| `go build ./...` | PASS after the review fix |
| `go test -count=1 -p 4 -skip '^TestKBDBDirectMCPStdioConformance$' ./cmd/... ./internal/...` | PASS after the review fix |
| `.\.bin\gsd.exe --help` | PASS |
| `.\.bin\gsd.exe gate line-endings --json` | PASS; CRLF, mixed newline, and BOM counts zero |
| `.\.bin\gsd.exe verify-workspace --workspace . --json` | PASS, exit 0; blockers, unresolved variables, and strict schema blockers empty |
| `.\.bin\gsd.exe gate check --base main --shipment 237-S --selective` | Exit 0, no configured validation gates; not additional test coverage |
| Shipment lifecycle topology and complete native hold scan | PASS at each task boundary and before final build |

`gsd verify` is not a supported command in this Go CLI; the supported
`verify-workspace` command above supplies the runtime verification.

The operator explicitly waived external kbdb startup/reliability failures.
Only `TestKBDBDirectMCPStdioConformance`, which launches live `kbdb.exe`,
was skipped. `TestMCPStdioConformanceRunnerWithMockServer` remained in the
passing suite. No TEMP/TMP override was used in this run.

The review-fix worker executed the FIFO and symlink leaf-swap regressions on
Linux/WSL ten times successfully, and adjacent reader regressions passed.
Darwin and FreeBSD test cross-compilation passed; this is compilation
evidence, not runtime execution on those platforms. Solaris/AIX helper
compilation passed; a Solaris package build encountered preexisting
`internal/ops` Flock portability errors, outside this shipment.

## Local review and documentation audit

Review skill, report-only: correctness, conditional security, evidence
consistency, and bounded post-fix maintainability review were applied.
Constitution, scope, and applicable supplemental repository-fit/validation
criteria were checked. No Python, template, agent, instruction, plugin,
or skill definition changed.

`PATTERN_RETRIEVAL_OK 8 classes`: RC-1, RC-2, RC-3, RC-5, RC-9,
RC-10, RC-11, and RC-12 informed evidence review.

Two distinct in-scope P2 findings were resolved in one local fix cycle:
the Unix FIFO leaf-swap blocking race and the historical checkpoint's
unpublished task-log reference. The reader now uses a nonblocking,
no-follow Unix open plus descriptor and post-open leaf checks; original
logs were published without rewriting their historical observations.
The bounded source delta re-review returned READY with no findings.

Documentation audit: `AUDIT_FINDINGS_RESOLVED`, applied under
`.github/instructions/shipment-documentation-audit.instructions.md`.
The original branch-tree audit examined revision
`a7a6f0047fe0759c583e4159db62e07504667387`; the missing-log correction
was verified in revision `33b086111e66d7ddedd39d7c3ae09f572e264018`.
This report, the follow-up capture, and its task-log citation receive
a bounded candidate-tree delta audit before their commit.

The initial local review had no unresolved code findings. Hosted round 1
then found the two contract defects below; both were fixed, regression
tested, and passed bounded delta review with no new findings. The full
waived suite and build passed again after those fixes. Local readiness
remains READY_WITH_FOLLOWUPS solely for tooling limitation `A20B041A`;
fresh hosted review and CI are still required for the advanced PR HEAD.

## Hosted review inventory

PR #84 round 1, review `5853884484`, observed HEAD
`f4f64c4e02ff74165ea3068376fb9830ad1d23f4`, submitted
`2026-11-11T04:30:46Z`:

| Source | Class | Severity | Finding and disposition |
|---|---|---|---|
| Thread `PRRT_kwDOVWDC_s62Bws5` and its review-body summary | RC-3 | P1 | Traversal path reused a valid cleaned cache key; fixed in `b84d4fb` by lexical validation before lookup, with end-to-end regression |
| Thread `PRRT_kwDOVWDC_s62BwtO` and its review-body summary | RC-7 | P2 | Relative merge-file scratch paths resolved twice; fixed in `b84d4fb` by absolute temporary paths, with non-dot relative workspace regression |

Both findings pass P-021 C1: they complete the authorized containment and
three-way verification contracts. The review body repeats those two
threaded findings and introduces no distinct suppressed finding.
Regression-first targeted runs failed for the reported behaviors before
correction and passed afterwards. Thread replies/resolution and the
body-disposition marker are recorded on GitHub after publication of the
fix; this committed inventory does not pre-claim those external actions.

## Follow-up and residual risks

- `A20B041A`: installed golangci-lint cannot consume this Go toolchain's
  export-data version. Lint is tooling-blocked, not claimed passing.
  Build, vet, formatting, and tests passed. Tool installation/upgrading is
  outside P-021 C1 scope; Stage owns deliberation. Capture records
  `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` for archived-stash discovery.
- The verifier reports backlogit 1.13.0 engine semantics unverified.
  Closure must obey the engine gate and use single-artifact safe-close
  when selected; no direct cascade is authorized by this warning.
- Foreign `references/skillopt`, `references/tokenmasterx`, and
  `references/waza` changes remain operator-owned and excluded.

## Operational-closure pre-merge handoff

Releasability: READY with the recorded nonblocking tooling follow-up;
hosted CI and engaged Copilot completion remain independent merge gates.
No release tag or publish step is introduced by this shipment.

- Invariants: unsafe installed paths are not read; LF/raw checksums remain
  compatible without hiding BOM drift; carry-forward restore is verified
  against the expected three-way merge before dropping its stash.
- ProposedAction: merge the reviewed CLI fix, then execute guarded
  single-artifact shipment closure. Risk: high for containment/data
  preservation; scope frozen to this shipment. Status: implemented and
  locally verified, not yet merged at this record's observed revision.
- Rollout: merge-only source change, then rebuild the CLI as needed.
- Owner: repository operator, with Ship performing merge-time checks.
- Validation window: merge-time smoke checks and the first subsequent
  verify-workspace/sync-main invocation.
- Healthy signals: verifier exit 0 without unsafe reads or false CRLF
  drift; clean carry-forward merge accepted and stash removed only after
  verification.
- Failure signals/rollback trigger: unsafe artifact accepted, unexpected
  checksum drift, stalled read, or carry-forward digest mismatch.
- Monitoring: deterministic CLI JSON, regression tests, CI, and preserved
  stash/error output; no daemon or dashboard is required.
- Rollback: stop affected operations, retain any recovery stash and local
  changes, and use an operator-approved revert PR of the implementation
  commits. Never reset or discard operator files to force convergence.
- Post-merge checks: confirm merge ancestry/two parents, run the rebuilt
  verifier, guarded sync-main, and closure-evidence gate; publish separate
  reviewed closure PR with mandatory P-020 compaction.
