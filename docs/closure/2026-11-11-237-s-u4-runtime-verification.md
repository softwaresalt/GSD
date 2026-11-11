---
title: "237-S U4 YAML engine compatibility verification"
doc_type: verification
shipment_id: "237-S"
feature_id: "230-F"
date: "2026-11-11"
last_code_affecting_head: "95348031b1c0accdf124de054d1626ea5dc89983"
verification_status: "PASS_WITH_FOLLOW_UP"
documentation_audit: "AUDIT_FOLLOWUPS"
---

# U4 verification and pre-merge handoff

## Observed implementation

Implementation `95348031b1c0accdf124de054d1626ea5dc89983` completes
`230.004-T`. This is an immutable observation, not current PR readiness.
U1–U3 were merged in PR #84; `237-S` and `230-F` remain active for closure.
Compiled compatibility defaults remain 1.11/1.12 (1.10 for the existing
behavior-specific entries); repository YAML, not Go literals, enables 1.13.
Unbound Go test callers retain the compiled baseline. Explicit workspace
and environment bindings still load YAML.

## Validator evidence

The workspace profile declares CLI/command validation, the required
`go run ./cmd/gsd --help` smoke, minimum verdict PASS, and no manual
checkpoints. Its required releasability-evidence list is empty.

| Probe | Observed result |
|---|---|
| Revised baseline/discovery tests before implementation adjustment | RED |
| Unsafe YAML symlink/parent/oversize regressions before review fix | RED |
| `go test -count=1 -p 1 ./internal/gates ./internal/shipmentclose ./internal/verifyworkspace` | PASS for initial U4 |
| `go test -count=1 -p 1 -run '^TestEngineRegistry' ./internal/gates` | PASS after final reader change |
| `go test -p 1 -skip '^TestKBDBDirectMCPStdioConformance$' ./cmd/... ./internal/...` | PASS on final source |
| `go build ./...` | PASS on final source |
| `go build -o .\.bin\gsd.exe ./cmd/gsd` | PASS on final source |
| `go run ./cmd/gsd --help` | PASS |
| `.\.bin\gsd.exe verify-workspace --workspace . --json` | Exit 0; backlogit 1.13.0 / 5d47e8d VERIFIED; no unverified-engine warnings |
| `.\.bin\gsd.exe gate line-endings --json` | Exit 0; zero CRLF, mixed-newline and BOM counts |
| Fresh leaf-diff capture/verify and shipment lifecycle gate | PASS |

`gsd verify` is unsupported; the supported workspace verifier above was used.
The operator waived only live KBDB conformance; TEMP/TMP were not overridden.
An earlier review-suite run failed the supervisor acknowledgement timing
assertion. The final complete suite passed, including shipmentclose; that
assertion was not waived. A runtime MCP image lock initially prevented a
binary overwrite; the old ignored executable was preserved under a unique
ignored name without terminating MCP processes, then the requested path rebuilt.

No templates changed, so three-profile rendering is not applicable.
Workspace verification reports frontmatter conformity and no blockers;
the deterministic gate-check command had no configured checks and is not
claimed as additional coverage.

## Local review and audit

The installed review skill ran report-only. Ship applied correctness,
constitution, maintainability, scope, conditional input-safety, and
repository-fit criteria directly; no Python or community resource definitions
changed. Evidence Consistency Reviewer audited the branch tree at
`d8c71de35d039e18a61ae6a35d13665af73a917c` under
`.github/instructions/shipment-documentation-audit.instructions.md`.
`PATTERN_RETRIEVAL_OK 8 classes`.

The in-scope P1 unsafe downstream YAML reopen was fixed in one local
review-fix cycle, regression-first. Both YAML files now use bounded,
descriptor-rooted regular-file reads, identity rechecks, and nonblocking
opens. Bounded source delta review found no remaining in-scope P0/P1.
The report's pre-publication candidate tree
`1c998bbae24c6b9851f273b79d815c166d5c427a` received a bounded delta audit;
this audit-result annotation was checked separately before commit.
Audit outcome: AUDIT_FOLLOWUPS.

Readiness is READY_WITH_FOLLOWUPS, never clean READY: in-scope P0=0/P1=0.
The following captures preserve the unresolved findings; capture does not
resolve them. None contradicts a closure gate's machine-readable field.

| Capture | Residual risk / disposition |
|---|---|
| `5C1888FB` | P1: existing verifyworkspace/shipmentclose consumers do not pass the explicit target to workspace-aware APIs. Fix requires files outside the three-file budget. Stage must authorize consumer wiring. Use cwd equal to the intended workspace for this release's CLI/closure checks. |
| `28320D0E` | Named Stage data-currency blocker: planning/review/Stage-memory summaries retain withdrawn 1.13 compiled-default claims. |
| `399B5BEE` | Historical resolved checkpoint cites unavailable local reconciliation/evidence paths; separate provenance repair captured. |
| `45CCBF59` | Named Stage provenance blocker: historical frontmatter-review citation does not resolve in the branch tree. |
| `264A3836` | Named Stage data-currency blocker: plan problem-frame count omits the fifth harvested source. |
| `A20B041A` | Previously captured lint/toolchain incompatibility; lint is not claimed passing. |

The five new entries were discovered against complete active and archived
stash records and current residual records, captured once before any PR
existed, and reread successfully. Their original PR/thread N/A values are
not backfilled. Task-level citations are in the backlogit comment; this
report is the durable run-level residual record.

## Operational handoff

Runtime verdict: PASS_WITH_FOLLOW_UP. Releasability: READY with the above
explicit residual risks; CI and engaged Copilot completion remain required.
The operator explicitly authorized U4 merge, named-shipment cascade closure
after merge/rebuild, and the closure PR merge, conditional on required gates.
No destructive closure has occurred at this observation.

- Invariants: YAML is workspace-configurable; unbound tests preserve the
  compiled baseline; prerelease and probe-surface mismatches fail closed;
  configuration links/nonregular/oversized inputs are not consumed.
- Rollout: merge-only, rebuild from merged main, then guarded classification
  and closure. No tag or package publication is required here.
- ProposedAction: merge U4 and perform machine-classified closure of
  `237-S` only. ActionRisk: high for backlog preservation; freeze scope.
  ActionResult: locally validated; merge and close remain external gates.
- Owner: repository operator; Ship executes approved merge-time checks.
- Validation window: merge-time smoke and the first subsequent verifier
  and closure invocations, with cwd bound to this repository.
- Healthy signals: verifier exit 0 with VERIFIED engine; closure classifier,
  engine probe and archive postconditions agree.
- Failure signals/rollback trigger: unexpected YAML authorization, unsafe
  read, engine/probe drift, or archive/postcondition failure.
- Monitoring: deterministic CLI JSON, regression results and closure
  evidence; no service/dashboard applies.
- Rollback: stop affected commands, preserve recovery evidence and operator
  files, and use an operator-approved revert PR. Never reset or discard
  foreign changes to force a pass.
