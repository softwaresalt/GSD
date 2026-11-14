# Runtime Verification and Documentation Consistency Audit Evidence — 240-S (233-F)

This record is the shipment evidence record for the Pre-Readiness Documentation
Consistency Audit and the runtime-verification validator evidence of shipment
`240-S` (feature `233-F`, Cross-Surface Parity Detector `PAR-01` (`S3`), Evidence &
Documentation Validator `DOC-01` (`S4`), and `239-S` stabilization follow-ups). It
is not the post-merge closure artifact.

## Revisions

* `last_code_affecting_head`: `79d61bde021c8acf4b4fde10c3bc7ca464958d76`
* Observed revision for the pre-readiness documentation consistency audit and
  persona review: `df1bac5f3763492b97bc678272e14fa1d062fb05` (bounded delta
  re-audit verified at `79d61bde021c8acf4b4fde10c3bc7ca464958d76` and the
  candidate tree adding this record)
* Branch: `feat/cross-surface-parity-detector-par-01-s3-evidence`

The commit that adds this file is never named inside this file; the PR body
`## Local Review Readiness` block carries the current reviewed HEAD.

## Pre-Readiness Documentation Consistency Audit

* Verdict: `AUDIT_FOLLOWUPS`
* Applied per `.github/instructions/shipment-documentation-audit.instructions.md`
  by the Evidence Consistency Reviewer against the branch tree at
  `df1bac5f3763492b97bc678272e14fa1d062fb05` and delta re-audited after the
  review-fix commit `79d61bde021c8acf4b4fde10c3bc7ca464958d76`.
* In-scope P1 findings resolved in `79d61bde021c8acf4b4fde10c3bc7ca464958d76`:
  `.github/skills/install-harness/SKILL.md` (`Formal Overlay Contract: backlogit`
  Fallback bullet) and `.github/skills/tune-harness/SKILL.md` (`backlogit overlay
  coherence checks` item 3) aligned with the `70C6BECC` graceful `agent-engram`
  restore degradation contract over `backlogit` `state_dump` and `docs/memory/`,
  with refreshed LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`
  (and a `240-S/233.008-T` note on `.github/instructions/backlogit.instructions.md`).
* Out-of-scope pre-existing items captured as P-021 C2 `DEFERRED SCOPE EXPANSION`
  stash entries: `8D23AC6E`, `04FE1006`, `89D1C522`, `1F226B5F`, `46D31390`,
  `52675F9F`, and `D5542BBC`.

## Local Review

* Mode: report-only; outcome `READY_WITH_FOLLOWUPS`; blocking findings
  `P0=0, P1=0`.
* Personas run: Correctness Reviewer, Security Reviewer, Template Integrity
  Reviewer, Schema-CLI-Docs Coupling Reviewer, and Evidence Consistency Reviewer
  (with `PATTERN_RETRIEVAL_OK 6 classes`: `RC-1`, `RC-2`, `RC-3`, `RC-7`, `RC-9`,
  `RC-10`).
* In-scope findings fixed in `79d61bde021c8acf4b4fde10c3bc7ca464958d76`:
  - `.github/skills/install-harness/SKILL.md` and `.github/skills/tune-harness/SKILL.md`
    restore-degradation overlay alignment + `.gsd/harness-manifest.yaml` checksums;
  - `internal/detectors/par/par01.go`: `templates/`-prefix parity with
    `resolveSourceTemplate`, `templates/` and `templates/backlog/registries`
    containment anchoring, and relative `WorkspaceRoot` normalization;
  - `internal/detectors/doc/doc01.go`: strict `close_evidence` `shipment_id`
    presence/match enforcement, symlink-safe `backlogItemExists` containment, and
    relative `WorkspaceRoot` normalization;
  - `internal/cli/cli.go`: reject option-like `--base -...` refs in
    `runGatePreReview` to prevent git option injection;
  - `internal/verifyworkspace/verify.go`: `extractEscalationDirectiveWindow`
    broadening-heading level tracking and strict closing-fence checks;
  - `internal/detectors/art/art02.go`: fail-closed `ART-02/backlog-root-error`
    when `queue/` or `archive/` is a symlink/reparse point.
* Out-of-scope findings captured as P-021 C2 `DEFERRED SCOPE EXPANSION` stash
  entries:
  - `8D23AC6E`: `docs/gates-reference.md` vs. `runGatePreReview` contract alignment
  - `04FE1006`: `templates/harness-config.yaml.tmpl` `1.4.0` `escalation.chain` / `unavailable_*` slots
  - `89D1C522`: pre-existing `2026-11-14` plan frontmatter and `d8c71de` `.gsd/config.yaml` manifest checksum reconciliation
  - `1F226B5F`: pre-existing `ART-01` inline marker prose on lines 905-906 of `install-harness/SKILL.md`
  - `46D31390`: pre-existing Python-era internal refs in tuning docs/skills and `targeted_checks` documentation
  - `52675F9F`: `crash-resumption-prune-on-restore-protocol.md` and `_orchestrator.agent.md` `70C6BECC` alignment
  - `D5542BBC`: low-severity `TierFallbackDict` / partial-registry `ProjectionAllowlist` / `Usage` synopsis polish

## Runtime Verification (validator evidence)

* Verdict: `PASS` (`surface: cli`, `adapter: command`).

| Probe | Result |
|---|---|
| `go build -o .\.bin\gsd.exe ./cmd/gsd` | exit 0 |
| `go run ./cmd/gsd --help` (`cli-help` validator probe) | exit 0; prints CLI usage cleanly |
| `go test ./internal/detectors/... ./internal/modelrouting/... ./internal/ops/... ./internal/cli/... ./internal/verifyworkspace/...` (at `79d61bde021c8acf4b4fde10c3bc7ca464958d76`) | PASS across all 8 packages (with `TEMP=%LOCALAPPDATA%\Temp` for `internal/deploy` zip overwrite tests) |
| `go vet ./...` | exit 0 |
| `gofmt -l cmd internal` | 0 files |
| `.\.bin\gsd.exe gate pre-review --base main --json` | exit 0; `ART-01`, `ART-02`, `PAR-01`, `DOC-01` all `ran` (`errored: 0`; `PAR-01` 0 findings, `ART-02` 0 findings; `DOC-01` 1 expected historical finding on `170-S-162-F` triggered only when local dirty `.gsd/config.yaml` is present; `ART-01` 2 pre-existing line-905/906 findings captured as `1F226B5F`) |
| `.\.bin\gsd.exe gate pre-review --base --output=/tmp/evil --json` | exit 2 (`Invalid --base ref "--output=/tmp/evil": must not start with '-'`) |
| `.\.bin\gsd.exe routing resolve --workspace . --site ship --kind escalation --unavailable gpt-6.1-sol --json` | exit 1; `ESCALATION_DEGRADED: chain-exhausted` |
| `.\.bin\gsd.exe verify-workspace --workspace . --json` | 0 blockers; `escalation_chain_directive_parity.ok == true` |
| `.\.bin\gsd.exe gate line-endings --json` | `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0` |

Manual checkpoints: none required. Blocked prerequisites: none. No unsupported
automation was simulated.
