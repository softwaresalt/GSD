---
shipment_id: "250-S"
feature_id: "243-F"
surface: "cli"
verdict: "PASS_WITH_FOLLOW_UP"
last_code_affecting_head: "2602ccfa8cc5b27a4e9fd6f29acc620a45e043af"
observed_revision: "2602ccfa8cc5b27a4e9fd6f29acc620a45e043af"
adapter: "command"
---

# 250-S Runtime Verification

## Scope

Shipment `250-S` changes the `gsd` CLI, workflow composites, pre-PR Linux CI
substrate, review escape commands, detector gates, generated harness surfaces,
and Windows startup containment tests. The CLI command adapter in
`runtime_validation.validator_manifest` was used.

## Environment prechecks

- The implementation branch was
  `feat/prompt-diet-skillc-and-pre-pr-ci`.
- The active lease was `ship-250-S-wave4-r4`.
- The candidate `gsd.exe` was rebuilt from the reviewed branch.
- CLI, schema, template, manifest, and task receipts were all available.
- WSL and Docker were unavailable as runnable Linux guests on this Windows host.

## Validator evidence

| Probe | Expected | Observed |
| --- | --- | --- |
| `go build ./...` | Exit 0 | PASS |
| `go build -o .bin/gsd.exe ./cmd/gsd` | Candidate binary builds | PASS |
| `go run ./cmd/gsd --help` | CLI starts and prints help | PASS |
| `.\.bin\gsd.exe --help` | Packaged CLI starts and prints help | PASS |
| `gsd workflow pre-pr --linux-ci --format toon` | Full local suite and pre-PR composite pass | PASS; 37 packages, Linux guest truthfully reported unavailable |
| `gsd verify-workspace --workspace . --json` | 0 blockers | PASS |
| `gsd gate pre-review --base main --json` | 0 findings | PASS |
| `gsd gate line-endings --base main --json` | 0 violations | PASS |
| `golangci-lint run --new-from-rev main` | 0 branch-new findings | PASS under the linter-built Go toolchain |
| Wave 4 static contract suite | Token, route, tool, pack and prefix contracts pass | PASS |
| Darwin alias regression | Trusted aliases pass; unsafe forms remain rejected | PASS |
| Adversarial review | `P0=0`, `P1=0` after fixes | PASS |

## Documentation consistency audit

Outcome: `AUDIT_FINDINGS_RESOLVED`.

The audit applied the shipment-wide documentation categories to the touched
plans, decisions, reviews, templates, installed mirrors, agent and skill text,
runtime evidence, backlog records, and closure surfaces. In-scope findings were
fixed and re-verified, including inline marker examples, missing H1 structure,
unresolved installed variables, and persisted receipt/evidence wording. The
reviewed files now agree on shipment identity, task state, route values, source
refs, evidence revisions, and manifest checksums.

## Tokenomics

`gsd tokenomics --shipment 250-S --format toon` reported:

| Metric | Value |
| --- | --- |
| LLM calls | 0 |
| LLM input/output/total tokens | `0` / `0` / `0` |
| AI cost | `0` |
| Shaper tokens saved | `6061` |
| TOON tokens saved | `116` |
| Evidence class | unavailable |
| Session attempts | 4 |

The zero-valued LLM fields are an explicitly unavailable producer-backed
telemetry result, not a claim that no model tokens were used.

## Follow-up risks

- The local host could not execute a WSL, Docker, or native-Linux guest.
  GitHub Actions remains the required environment for isolated Linux guest
  execution and race-enabled evidence.
- The combined Draft PR must remain green after the in-branch closure commit.
- Copilot review completion and thread/body disposition must pass for every
  pushed candidate head.

These conditions do not change the CLI validator result for the exercised
surface. The minimum local verdict is preserved as `PASS_WITH_FOLLOW_UP`;
release readiness still requires Phase 1 CI and the P-014/P-018 gates.

## Operational handoff

- Monitoring: CLI smoke checks, `verify-workspace`, topology gates, and GitHub
  Actions on the current PR head.
- Rollback: revert the final two-parent merge commit.
- Owner: Ship/operator.
- Validation window: current PR CI plus the first full `main` CI run after merge.
