---
schema_version: "1.0.0"
artifact_type: "ship-session-memory"
shipment_id: "251-S"
feature_id: "244-F"
session_id: "ship-251-s-dark-3"
branch: "feat/single-binary-install-bootstrap"
head_sha: "1982d5fae6deb20971a8947f7ba689d0014f5ae4"
phase: "review-fix-cycle-cap-halted"
status: "active"
created_at: "2026-12-01T11:23:33Z"
updated_at: "2026-12-01T11:23:33Z"
review_verdict: "BLOCKED"
---

# Ship 251-S Review-Fix Cycle-Cap Halt

## Recovery anchor

- Session: `ship-251-s-dark-3`
- Role: `ship`
- Shipment: `251-S`
- Feature: `244-F`
- Branch: `feat/single-binary-install-bootstrap`
- Immutable review HEAD: `1982d5fae6deb20971a8947f7ba689d0014f5ae4`
- Halt reason: the End-of-Ship adversarial review exhausted all three permitted
  review-fix cycles with `3 P0` and `13 P1` unresolved in-scope findings.
- P-021 C2 capture is persisted but is not a disposition of the in-scope blockers.
- Git `HEAD` was not advanced while writing this memory record.
- The six foreign `references/*` gitlinks and
  `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`
  remain untouched by this handoff.

## Commit ledger

### Task implementation commits

| Task | Commit |
|---|---|
| `244.001-T` | `433198ce267ae0f9abe904d7efa5688bde983fdc` |
| `244.002-T` | `26b22fad632a81cb0533de8b75b5c6af0c681238` |
| `244.003-T` | `c9a48260e6fcf60c3819c2de53b086665ee05af2` |
| `244.004-T` | `019cc47b793a0cd542c9410ea80f4abc20e142ad` |
| `244.005-T` | `27232c42838d48ed69b9b4b64d07440af173bd94` |
| `244.006-T` | `dee306dab0d385facb1dcae6ae40c8ad5e8d8d63` |
| `244.007-T` | `47dcaad6601ec524579d6e3c150c82daeb1dbdd2` |
| `244.008-T` | `208cba41edd22ee8a1a4887a6fde9e2672c4b386` |
| `244.009-T` | `cca92ce055e4947b11f7de4f3d2904ad637fcbbd` |
| `244.010-T` | `468c23512cd9b07d1d59b8e9fd93ca41cc6bdb0e` |
| `244.011-T` | `092137c95c15724f15cdd3f973bc19cf2293fa3f` |
| `244.012-T` | `92680bb2bcb0247b32eac01020a9bc4f7108ba97` |
| `244.013-T` | `fc4f3b454654469a6d6700ef2e674d5ed66b7145` |
| `244.014-T` | `c7508074787158539d6d60e0a6f9a30cf82e18fd` |
| `244.015-T` | `3681776eb8258f09745da8171b5af34dea415ec2` |
| `244.016-T` | `c608bef26c8d73008f90d49da9dc9745096cedb6` |

Shared-file receipt synchronization commits:

- `9a668948002c9b830c8fde0a61caf6b566b36d5f` — shared
  `internal/deploy/deploy.go` receipt parity.
- `a92614812b201bc0f0b8f9685a69f7f1e87ce5fd` — shared
  `.gsd/harness-manifest.yaml` receipt parity.

Review-fix commits:

- Cycle 1: `f2159bc8e126eca92eaad7051b7b589a04883e36`
- Cycle 2: `3827d04b9ba06ad534416bd6251a3a0b7cd1af31`
- Cycle 2 regression repair: `ee6fd331f63e37af9317131532056920529c9e74`
- Cycle 3 / halted HEAD:
  `1982d5fae6deb20971a8947f7ba689d0014f5ae4`

All 16 task receipts were recorded with `PASS`, `P0=0`, and `P1=0` before the
review-fix cycle cap was reached.

## Unresolved Tier-A findings

| ID | Severity | Reviewer(s) | Exact `File:Line` | Problem | Concrete fix for the next authorized cycle |
|---|---|---|---|---|---|
| `A01` | P0 | Anchor, Reviewer-B, Reviewer-C | `internal/deploy/deploy.go:548-600` | Implicit workspace archives may select an unauthenticated neighboring executable, or pair `os.Executable()` with an unauthenticated archive, then record self-computed hashes as trusted activation expectations. | Require verified provenance for an implicit archive/executable pair; validate regular non-linked state and executable header before staging; reuse `os.Executable()` only with a verified archive or fail closed. |
| `A02` | P0 | Anchor, Reviewer-C | `internal/deploy/deploy.go:1088-1231,1508-1518` | Passive and execution-time pack detection retains unchecked `exec.LookPath`, symlink-following `os.Stat`, inherited-environment execution, and a fail-open `testdrive` Git-index probe. | Restrict detection/execution to contained, non-linked, untracked workspace binaries; use a bounded allowlisted probe environment; fail closed on Git probe errors. |
| `R-01` | P0 | Reviewer-C; Anchor-verified | `internal/deploy/deploy.go:1031-1033` | `ResolveInstallHomeE` trusts an ordinary target workspace as unpacked `GSDHome` after `ErrBundleAliasUnbound` when three marker files are present. | Remove the implicit `return workspace, nil` source-workspace fallback; only explicit `--home`/`GSD_HOME` or independently authenticated source provenance may select an unpacked target. |
| `A05` | P1 | Anchor, Reviewer-B, Reviewer-C | `internal/deploy/scaffold_surfaces.go:88-104,188,498` | Secret-bearing backups use permissive directories/live mode, and a `0o640` live config can be widened to `0o644`. | Create backup directories `0o700` and backups `0o600`; retain or mask existing live modes so a restrictive mode is never widened. |
| `A06` | P1 | Reviewer-C; Anchor-verified | `internal/deploy/deploy.go:410,490-496` | `git check-ignore --no-index` can misclassify tracked files, probes omit ZIP/manifest paths, and broad rule re-append overrides unrelated negations. | Remove `--no-index` or independently reject tracked targets; probe all runtime artifacts; reassert only narrow managed rules or fail before overriding operator negations. |
| `A07` | P1 | Anchor, Reviewer-B, Reviewer-C | `internal/deploy/engine.go:35-51,377-395` | `BootstrapPlan.GSDHome` is bound only by path; same-path replacement and ambient sources when `GSDHome == ""` are not detected. Execution still depends on unexported options. | Add immutable source digest/identity to the plan, revalidate it, prove `GSDHome == ""` remains empty, derive execution from exported plan fields, and reject missing frozen pack authority. |
| `A08` | P1 | Reviewer-B, Reviewer-C | `internal/deploy/engine.go:130-156` | A nil action executes `work()` when a plan exists, so omitted/unapproved actions still mutate; context is not threaded through all step bodies. | Execute only approved plan actions in order, reject unknown actions, skip omitted actions, and thread `ctx` into ignore, Git, download, and update operations. |
| `A09` | P1 | Anchor, Reviewer-B, Reviewer-C; Evidence Consistency | `templates/harness-config.yaml.tmpl:28-29` | Literal `1.13+` lists remain and declared presence-aware compatibility placeholders are absent, so exact pins, `[]`, omitted fields, and `min_*` state can be overwritten. | Replace hardcoded lines with the declared raw placeholders and add round-trip tests for omitted, null, `[]`, exact pin, `min_*`, and nested compatibility states. |
| `A11` | P1 | Reviewer-C; Anchor-verified | `internal/bundle/bundle.go:536-568` | A custom-named unversioned ZIP can fall through without version or digest verification when a manifest exists in the same directory. | Require every unversioned explicit ZIP to be bound to a verified manifest matching the requested version and exact bundle path or verified alias digest; otherwise return `ErrBundleVersionMismatch`. |
| `A17` | P1 | Anchor; Evidence Consistency | `scripts/mcp/install.ps1:29-31` and `.backlogit/archive/244.016-T.md:53` | No `scripts/mcp/bun.lock` exists, so frozen dependency installation is not reproducible; the tracked producer contradicts committed U16 provenance with no supersession record. | Commit and verify a lockfile, enforce frozen installation, and record the U16 producer supersession plus ownership/evidence alignment. |
| `A21` | P1 | Reviewer-B, Reviewer-C | `internal/deploy/packbins_test.go:82-95` | Tests only assert Engram pattern prefixes and do not exercise complete release names, synthesized fallbacks, or baseline digest selection. | Add table-driven tests for all Backlogit, Engram, and KBDB full asset names through matching, synthesis, fallback, and pinned digest resolution. |
| `A33` | P1 | Anchor, Reviewer-B, Reviewer-C; Evidence Consistency | `.backlogit/archive/244.012-T.md:37-39` and `internal/verifyworkspace/contracts_test.go:374` | Five post-task-review-fix files remain outside every shipment task File Budget, and receipt/provenance ownership is absent. | Record durable review-fix ownership for the five paths and bind pre-PR evidence at the converged HEAD; reconcile stale task provenance without altering task contracts outside an authorized work unit. |
| `R-02` | P1 | Reviewer-C; Anchor-verified | `internal/bundle/bundle.go:572-640` | Legacy `.bin` alias resolution can return `ErrRuntimeManifestInvalid`, aborting `.gsd` fallback and source-home recovery when the manifest or running executable belongs elsewhere. | Treat foreign manifest/executable identity as `ErrBundleAliasUnbound`, continue to `.gsd`, and bind `.bin` aliases only to a manifest/runtime pair that actually describes that alias. |
| `G-01` | P1 | Anchor, Reviewer-A, Reviewer-B, Reviewer-C; Evidence Consistency | `.backlogit/queue/251-S.md:1`, `docs/reviews/`, `docs/closure/` | There is no committed 251-S documentation audit, bounded delta re-audit, current-HEAD pre-PR receipt, current contiguous full-suite pass, or runtime-verification record. | Complete in-scope evidence/documentation fixes, run the 10-category audit and delta re-audit, perform runtime verification, obtain a clean full suite, and record a passing pre-PR receipt at the converged HEAD. |
| `G-02` | P1 | Anchor, Reviewer-A, Reviewer-B, Reviewer-C | `.github/skills/review/SKILL.md:184` | Caller-bound `escape_checks` was not supplied, so the RC-01 pre-review gate is unverified. | Run and bind `gsd review escape-prompt --files <complete-scope> --max-tokens 150 --format toon` and supply `escape_checks` to the final re-review. |
| `G-03` | P1 | Evidence Consistency Reviewer | `.backlogit/checkpoints/checkpoint-20261130-155551.json:1` | The checkpoint is `resolved` while preserving a `blocked` destructive reset proposal and no committed approval/disposition provenance. | Add a durable factual disposition proving the explicitly approved mixed reset and resulting rebound receipts, without rewriting immutable historical checkpoint semantics in place. |

## Lower-severity residual summary

The final re-review records `P2=9` and `P3=4`.

- P2 includes C1 follow-ups for MCP documentation, feature task-count
  reconciliation, `scripts/mcp/install.ps1` environment/reparse safety,
  `A13` hardlink/case-fold hardening, dangling evidence references, archived
  task metadata, residual policy wording, and `A20` nil registration handling.
- P3 includes `A26` engine-line artifact coverage, `A30` Backlogit probe
  precedence, `A36` UTC memory alignment, and `A37` installation phase/pack
  wording.
- Captured P-021 C2 stash IDs:
  - `A03` → `D932E04B`
  - `A04` → `EF047BA9`
  - `A10` → `A040699F`
  - `A14` → `B86252A7`
  - `A18` → `53317B24`
  - `A22` → `5A4A652C`
  - `A23` → `2FB2691C`
  - `A24` → `016D5BFE`
  - `A25` → `C2CA4A05`
  - `A28` → `B81F52C3`
  - `A29` → `56EE34AE`
  - `A32` → `8A75627A`

## Full-suite timeout observations at `1982d5f`

The cycle-3 full-suite attempt produced four package-level Go 10-minute test
binary timeouts under parallel `go test ./...` load. These were non-deterministic
package deadlines, not deterministic assertion failures: each exact package
rerun passed when run after the parallel suite completed.

| Package / test invocation | Timeout | Observed cause and rerun outcome |
|---|---|---|
| `github.com/softwaresalt/GSD/internal/cli` — `go test ./internal/cli -count=1` | Go test binary reached `10m0s` during the parallel full suite | The package test process competed with deploy/gates/startupscript Git/process-heavy suites and exceeded the package deadline; the exact package rerun passed. |
| `github.com/softwaresalt/GSD/internal/deploy` — `go test ./internal/deploy -count=1` | Go test binary reached `10m0s` during the parallel full suite | Installer integration, zip, subprocess, and Windows live-fixture tests accumulated under shared full-suite I/O/process pressure; the exact package rerun passed. |
| `github.com/softwaresalt/GSD/internal/gates` — `go test ./internal/gates -count=1` | Go test binary reached `10m0s` during the parallel full suite | Git/worktree and detector subprocess tests were delayed by concurrent package load; the exact package rerun passed in isolation. |
| `github.com/softwaresalt/GSD/internal/startupscript` — `go test ./internal/startupscript -count=1` | Go test binary reached `10m0s` during the parallel full suite | PowerShell/MCP startup and conversion fixtures exceeded the package deadline under concurrent CLI/deploy/gates load; the exact package rerun passed. |

No timeout should be treated as a current-HEAD full-suite pass. The next
authorized cycle must obtain one contiguous `go test ./...` pass or an
operator-approved, evidence-backed suite-governance disposition.

## Resume requirements

1. Operator must provide an explicitly authorized new review-fix work unit; the
   exhausted cycle cap cannot be self-authorized.
2. Recover from the active guarded checkpoint created for this halt.
3. Preserve `HEAD = 1982d5fae6deb20971a8947f7ba689d0014f5ae4` until the
   authorized new work unit begins.
4. Remediate the 16 Tier-A blockers above, then rerun a complete contiguous
   regression, adversarial delta review, evidence audit, pre-PR, runtime
   verification, and topology/readiness gates.
5. Do not resolve the active halt checkpoint until a confirmed resume/review
   recovery or final ownership-consistent closure.
