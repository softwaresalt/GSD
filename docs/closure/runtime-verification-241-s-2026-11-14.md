# Runtime Verification and Documentation Consistency Audit Evidence — 241-S (234-F)

This record is the shipment evidence record for the Pre-Readiness Documentation
Consistency Audit and the runtime-verification validator evidence of shipment
`241-S` (feature `234-F`, Post-240-S Stabilization, Detector External-Bundle
Parity, Observation-Set/Gitlink/MCP Hardening, and Standard `golangci-lint`
Restoration). It is not the post-merge closure artifact.

## Revisions

* `last_code_affecting_head`: `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03`
* Observed revision for the pre-readiness documentation consistency audit and
  persona review: `e8dc7e9d4d404229c7beb7b0e441bc9daac91e03` (initial
  5-persona + `rubber-duck` review at `20ae552`, bounded delta re-audits at
  `ac4d9a0`, `91d9532`, `28cb398`, and PR #98 Copilot review-fix deltas at
  `7fd486d`, `093f850`, and `e8dc7e9`)
* Branch: `feat/post-240-s-stabilization-detector-external-bundl`

The commit that adds this file is never named inside this file; the PR body
`## Local Review Readiness` block carries the current reviewed HEAD.

## Pre-Readiness Documentation Consistency Audit

* Verdict: `AUDIT_FOLLOWUPS`
* Applied per `.github/instructions/shipment-documentation-audit.instructions.md`
  by the Evidence Consistency Reviewer against the committed branch tree at
  `20ae552`, delta re-audited at `ac4d9a0` and `91d9532` (`AUDIT_FINDINGS_RESOLVED`),
  and re-verified against the candidate tree adding this record.
* In-scope findings resolved in `ac4d9a0` and `91d9532`:
  - `.github/agents/_orchestrator.agent.md:359` and
    `templates/agents/_orchestrator.agent.md.tmpl:449`: aligned distributed
    deployment mode wording to `plugin-distributed (plugin-global)`.
  - `docs/design-docs/crash-resumption-prune-on-restore-protocol.md:135-136`:
    replaced historical Python verification/test paths with active Go symbols
    (`VerifyWorkspaceMap` checks `backlog_registry_cli_surface` and
    `backlogit_engine_compatibility` in `internal/verifyworkspace/verify.go`,
    plus `internal/checkpoint/*_test.go` and
    `internal/harnesssurfaces/ship_harness_activation_test.go`).
  - `docs/gates-reference.md:678-680`: replaced retired Python `topology.py`
    reference with `EvaluatePredecessorClosureComplete` in
    `internal/gates/topology.go` invoking `ClosureArtifactComplete` in
    `internal/gates/closure_contract.go`.
  - `.github/skills/install-harness/SKILL.md`: aligned remaining packaging,
    bundle, verification, and version cross-references to `go.mod`,
    `internal/bundle/bundle.go`, `internal/verifyworkspace/verify.go`,
    `resolveDefaultBranch`, and `internal/version/version.go`.
  - `.gsd/harness-manifest.yaml`: refreshed LF-normalized SHA-256 checksums for
    `.github/agents/_orchestrator.agent.md`
    (`3305417f3c6565ffdfe0af9ee8b5bd5b3b555d186c3352e8adfb5bee2a5f887c`) and
    `.github/skills/install-harness/SKILL.md`
    (`29600f091b071e985e5301afa11ddc4a7884a3d2ac50eb577b978fb363585bf6`);
    `verify-workspace` confirms 101/101 manifest checksums unchanged.
* Out-of-scope pre-existing items captured as P-021 C2 `DEFERRED SCOPE EXPANSION`
  stash entries: `716A4D73`, `3097EAF1`, `B48A155F`, and `60FD0764`.

## Local Review

* Mode: report-only; outcome `READY_WITH_FOLLOWUPS`; blocking findings
  `P0=0, P1=0`.
* Personas run: Correctness Reviewer, Template Integrity Reviewer, Security
  Reviewer, Evidence Consistency Reviewer, and `rubber-duck` adversarial
  reviewer.
* In-scope findings fixed in `ac4d9a0`, `91d9532`, and `801f3dc`:
  - `internal/detectors/par/par01.go` & `par01_test.go`: emit explicit
    `PAR-01` finding when an explicit `.zip` `gsd_home` path does not exist on
    disk; avoid short-circuiting `par01ResolveTemplateRoot` on whitespace-only
    `DetectorMetadata["gsd_home"]` and honor typed `ctx.GSDHome`.
  - `internal/verifyworkspace/verify.go` & `contracts_test.go`: read workspace
    escalation mirrors via `safeInstalledArtifactBytes` (symlink/reparse/size
    bounds), propagate `openZipBundle` / `ReadFile` errors directly when
    `homeBundle.IsZip()`, contain directory `homeAbs` via
    `ops.ResolveContainedPath`, trigger parity checks via
    `hasAnyEscalationMirrorFile`, and add end-to-end `1.4.0` template render +
    `CheckModelRoutingEscalationConfig` validation.
  - `internal/shipmentclose/workflow.go`: preserve non-archived shipment errors
    in `RecoverCascadeClose` (`post_close.failures`) instead of overwriting
    failure diagnosis when shipment status/location failed.
  - `docs/design-docs/crash-resumption-prune-on-restore-protocol.md`,
    `docs/gates-reference.md`, `.github/agents/_orchestrator.agent.md`,
    `templates/agents/_orchestrator.agent.md.tmpl`, and
    `.github/skills/install-harness/SKILL.md`: cross-reference and manifest
    alignment.
  - `internal/ops/registry_test.go` & `internal/verifyworkspace/contracts_test.go`:
    `gofmt` alignment.
  - `internal/ops/boundedreader.go`, `exec_test.go`, `lifecycle.go`, and
    `mcp_test.go` (`7fd486d`, PR #98 Copilot review): propagate underlying
    `Close()` errors in `ReadBoundedJSONAndVerifyClosed` (with injected close
    failure test) and hold `.process-lifecycle.lock` across write + readback in
    `RecordAndReadProcessLifecycleEvents` (with
    `TestRecordAndReadProcessLifecycleEventsConcurrentRotation`).
  - `internal/gates/closure_contract.go`, `topology.go`, and
    `line_endings_test.go` (`093f850`, PR #98 Copilot review `5909213718`):
    enforce `time.Parse(time.RFC3339Nano, ...)` inside
    `IsStrictUTCTimestampZ` and delegate `closureDueUTC` to it so impossible
    calendar/hour timestamps are rejected.
  - `internal/cli/cli.go` and `cli_test.go` (`e8dc7e9`, PR #98 Copilot review
    `5909246119`): mark `--base <ref>` as required in `GateUsage` synopsis
    (`gsd gate pre-review --base <ref> [--json]`) to match `runGatePreReview`
    and `docs/gates-reference.md`.
* Out-of-scope findings captured as P-021 C2 `DEFERRED SCOPE EXPANSION` stash
  entries:
  - `716A4D73`: harden `RunClassifyOnly`/`RunCascadeClose`/`RecoverCascadeClose`
    `evPath` reads via `loadEvidenceRecordMap` and shipment/feature identity
    checks (`internal/shipmentclose/workflow.go:406,733,1515`).
  - `3097EAF1`: symlink/reparse leaf checks in `bundle.IsZipPath`/`openZipBundle`,
    `linkInPath` on `docsonlycheck.go` backlog reads, and `baseRef` validation
    in `VerifyCheckpointTerminalCondition` Case (b).
  - `B48A155F`: gate `par01ResolveTemplateRoot` in-workspace `templates/`
    detection on GSD markers and surface `bundle.Open(homeAbs)` errors in
    `VerifyWorkspaceMap`.
  - `60FD0764`: repair pre-existing Config Write-Back table split and `1.4.0`
    prose in `.github/skills/install-harness/SKILL.md:513`, sync
    `_orchestrator.agent.md:9-10` frontmatter routes, and align
    `templates/agents/_orchestrator.agent.md.tmpl:116,589` template filename.

## Runtime Verification (validator evidence)

* Verdict: `PASS` (`surface: cli`, `adapter: command`).

| Probe | Result |
|---|---|
| `go build -o .\.bin\gsd.exe ./cmd/gsd` | exit 0 |
| `.\.bin\gsd.exe --help` (`cli-help` validator probe) | exit 0; lists all subcommands cleanly |
| `go test -p 2 -count=1 ./...` (with `TEMP=%LOCALAPPDATA%\Temp` for `internal/deploy` zip overwrite tests) | PASS across all Go packages (`cmd/gsd`, `backlogroot`, `backlogsuf`, `bundle`, `checkpoint`, `cli`, `deploy`, `detectors`, `detectors/art`, `detectors/doc`, `detectors/par`, `docsonlycheck`, `eval`, `eval/benchmark`, `frontmatter`, `gates`, `gitops`, `harnessread`, `harnesssurfaces`, `jsonschema`, `markdownlintscope`, `modelrouting`, `ops`, `schemacontracts`, `shipmentclose`, `startupscript`, `telemetry`, `testgraph`, `verifyworkspace`, `version`) |
| `go vet ./...` & `GOOS=windows go vet ./...` | exit 0 on both host and Windows cross-check |
| `GOTOOLCHAIN=go1.27.0 golangci-lint run` & `GOOS=windows` (`linters.default: standard`) | `0 issues.` on both host and `GOOS=windows` |
| `gofmt -l cmd internal` | 0 files |
| `.\.bin\gsd.exe verify-workspace --workspace . --json` | 0 blockers, 0 warnings, 0 unresolved; 101/101 manifest checksums `unchanged` |
| `.\.bin\gsd.exe gate pre-review --base main --json` | exit 0; `ART-01`, `ART-02`, `PAR-01`, `DOC-01` all `ran` (`errored: 0`, `total_findings: 0`) |
| `.\.bin\gsd.exe gate line-endings --json` | `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0` |
| `npx --yes markdownlint-cli2` (all modified `.md` files) | `0 issues in 0 files` |
| `.\.bin\gsd.exe gate pipeline-topology --mode agent --shipment 241-S --phase lifecycle --json` | `status: pass` |
| `TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity` | PASS (`0.53s`) — verifies external `GSDHome`/`.zip` resolution without source-tree fallback and canonical MCP tool allowlist parity |
| `TestCascadeCloseEnforcesProtectedObservationSetInvariance` | PASS (`0.49s`) — verifies `RunCascadeClose` and `RecoverCascadeClose` fail closed on non-manifest `observation_set` mutation |
| `TestGitlinkWorktreeFingerprintRejectsDeeplyNestedIgnoredSubmoduleAndNewlyIgnoredFiles` | PASS (`19.38s`) — verifies recursive submodule gitlink fingerprinting and newly-ignored path capture |
| `TestGolangciLintConfigRestoresStandardDefaultSet` & `TestGolangCILintConfig_V2SchemaAndReferencesExclusion` | PASS — verifies `.golangci.yml` `linters.default: standard` restoration, LF-only check, and v2 schema invariants |
| `TestKBDBDirectMCPStdioConformance` | PASS (`22.78s`) — verifies deterministic Windows process-tree drain and stdio EOF readiness |

Manual checkpoints: none required. Blocked prerequisites: none. No unsupported
automation was simulated.
