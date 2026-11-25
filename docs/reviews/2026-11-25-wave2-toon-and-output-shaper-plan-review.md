---
attempts:
    - artifact: docs/reviews/2026-11-25-wave2-toon-and-output-shaper-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 5
      plan_revision: 1
      verdict: FAIL
    - artifact: docs/reviews/2026-11-25-wave2-toon-and-output-shaper-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 0
      plan_revision: 2
      verdict: PASS
latest_artifact: docs/reviews/2026-11-25-wave2-toon-and-output-shaper-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 0
plan_id: wave2-toon-and-output-shaper
plan_path: docs/plans/2026-11-25-wave2-toon-and-output-shaper-plan.md
plan_revision: 2
verdict: PASS
---

# Wave 2 TOON and Output Shaper Plan Review

## Latest Review Summary

## Plan Review

* `dispatch_mode: multi-agent`
* `decision: PASS`
* **Attempt**: `2` (reviewed `plan_revision: 2`, delta pass following Pass 1 commit `5472335`)
* **Open Counts**: `P0: 0`, `P1: 0`, `P2: 0` (all Pass 1 `P1`/`P2` items and Pass 2 Go 1.24 / SPEC v4.4 delta refinements folded in place into `revision: 2`)
* **Plan Hardening Check (`P-006`)**: Required (`Requires plan hardening: yes`) and satisfied (`FM-W2-1`..`FM-W2-5`, 3-threat model bounds, and `strict-safety` `ProposedAction` / `ActionRisk` / `ActionResult` ledger `PA-W2-1`..`PA-W2-3` complete).

### Persona Coverage & Consensus (`Pass 2 — Targeted Delta & Multi-Model Consensus`)

| Persona | Route / Mode | Pass 2 Delta Verdict | Resolution Summary |
|---|---|---|---|
| `Architecture Strategist` | Subagent (`anchor_review`: `gpt-6.2-sol`, `high`) | `Unique` delta items folded in place -> `0` open `P0`/`P1` | Verified `Encode` vs `EncodeAdaptive` separation, `ShapePure` vs `Shape` split, and single-owner MCP `stdin`; its 4 Go 1.24 / SPEC v4.4 edge refinements (empty TOON `{}` root + canonical decimal values, `mcpTOONTextWriter` `io.Closer` + native `--help` forwarding, `Guard`+`NavCap` joint prefix fallback + `<= 240B` clipped failure locus, and Go 1.24 `logsRoot.OpenFile` `O_EXCL` commit + reachability check) are incorporated verbatim in `revision: 2`. |
| `Security Lens Reviewer` | Subagent (`multi-agent`) | `PASS` (`0 P0`, `0 P1`) | Confirmed all 3 Pass 1 `P1`s and `strict-safety` / quota `P2`s resolved; its Go 1.24 `logsRoot.OpenFile` `O_EXCL` + post-`EvalSymlinks` UNC re-check advisories are folded in place. |
| `Agent-Native Parity Reviewer` | Subagent (`multi-agent`) | `PASS` (`0 P0`, `0 P1`) | Confirmed single-owner MCP `stdin` + startup `--default-format`/`GSD_MCP_DEFAULT_FORMAT` (`D6`/`FM-3` reconciled) and `runCheckpointWithFormat`/`runOpWithFormat` parity; `MCPUsage` and `io.Closer` advisories folded in place. |
| `Constitution Reviewer` | Subagent (`multi-agent`) | `PASS` (`0 P0`, `0 P1`) | Confirmed Principle I–XI and `P-001`..`P-021` compliance (`P-004` compilable RED stubs, `P-011` semantic branch `feat/toon-and-output-shaper`, `P-021 C5` non-retiring stash refs). |
| `Scope Boundary Auditor` | Subagent (`multi-agent`) | `PASS` (`0 P0`, `0 P1`) | Confirmed 100% Wave 2 scope (`AC5`, `AC6`, `AC8`), zero Wave 3/4 scope creep, `<= 3` files/unit width isolation, and `947C9FD0`/`E547CB70` stash retention. |
| `Python Reviewer` (Go 1.24 rubric) | Subagent (`multi-agent`) | `PASS` (`0 P0`, `0 P1`) | Confirmed Go 1.24 API signatures, bounds, and static/lint/build verification; its 3 `P2` advisories (`{}` empty TOON decode, `mcpTOONTextWriter` `io.Closer`/`json.RawMessage`, Go 1.24 `os.Root` `O_EXCL`) are folded in place. |
| `Learnings Researcher` | Subagent (`Step 1.8`) | `PASS` | All 13 relevant `docs/compound/` learnings mapped and enforced. |

### Harvest Admission Gate

* `HARVEST_ADMITTED`: `verdict: PASS` recorded at `latest_attempt: 2` matching current frontmatter `revision: 2` with `dispatch_mode: multi-agent` across all 7 personas.

## Plan Review

* `dispatch_mode: multi-agent`
* `decision: FAIL`
* **Attempt**: `1` (reviewed `plan_revision: 1`)
* **Open Counts**: `P0: 0`, `P1: 5`, `P2: 7`, `P3: 2`
* **Plan Hardening Check (`P-006`)**: Required (`Requires plan hardening: yes`) and present, with `strict-safety` `ProposedAction` / `ActionRisk` table requiring completion of `change_kind`, `approval_required`, `ActionResult`, and `ActionRisk: high` alignment (`P2`).

### Persona Coverage (`Pass 1 — Full Multi-Model Consensus`)

| Persona | Route / Mode | Recommendation | Summary |
|---|---|---|---|
| `Architecture Strategist` | Subagent (`anchor_review`: `gpt-6.2-sol`, `high`) | `FAIL` | Flagged `P1`s on TOON SPEC v4.4 vs adaptive fallback separation, MCP single-transport ownership, `NavCap <= 2,400` + `Guard` precedence, and pure `ShapePure` vs spill-persistence boundary; `P2`s on `Folds.lean` preconditions, `D6` disposition, and deterministic inline test fixtures. |
| `Security Lens Reviewer` | Subagent (`multi-agent`) | `FAIL` | Flagged `P1`s on `ops.ReadContainedReviewFile` + bounded `stdin` (`MaxInputBytes + 1`), pre-`EvalSymlinks` `WorkspaceRoot` UNC/device/reparse checks + `os.OpenRoot` spill containment + suppressing spill pointers on skipped/failed spills, and `[N]` header pre-allocation bomb + JSON `\uD800..\uDFFF` surrogate/duplicate-key ingress checks; `P2`s on `.gsd/runtime/logs/` quota/`DisableSpill` and `strict-safety` fields. |
| `Agent-Native Parity Reviewer` | Subagent (`multi-agent`) | `FAIL` | Flagged `P1`s on MCP notification silence / `-32601 NOT CALLABLE` precedence / format conflict `-32602` handling and `runCheckpointWithFormat` / `runOpWithFormat` forwarding unknown flags (`--origin`), `--help`, `SCAN_ERROR` empty-stdout exit `1`, and `op list`/`allowlist`; `P2`s on `harness verdict` JSON boundary and `--default-format` / `GSD_MCP_DEFAULT_FORMAT`. |
| `Constitution Reviewer` | Subagent (`multi-agent`) | `PASS` | `0 P0`, `0 P1`; `P2` advisories on compilable `P-004` Go RED stubs, `<= 0` option fail-safe defaults, `(16<<20)+1` lookahead, `Result.SpillErr`, and `P-021 C5` non-retiring stash references until Wave 4. |
| `Scope Boundary Auditor` | Subagent (`multi-agent`) | `PASS` | `0` findings; confirmed 100% Wave 2 coverage (`AC5`, `AC6`, `AC8`), zero Wave 3/4 scope creep, `<= 3` files/unit width isolation, and `947C9FD0`/`E547CB70` stash retention. |
| `Python Reviewer` (Go 1.24 rubric) | Subagent (`multi-agent`) | `FAIL` | Flagged `P1`s matching Security/Parity/Architecture on un-dereferenced Windows reparse checks + `+1` lookahead, `AnalyzeShape` return type / envelope uniformity / `WithMaxTabularDepth` vs `WithMaxInputDepth`, and MCP stream correlation; `P2`/`P3` on `FoldGoTest` panic-without-FAIL flushing and `gofmt`/`go vet`/`golangci-lint`/`go build` verification commands. |
| `Learnings Researcher` | Subagent (`Step 1.8` pre-review) | `PASS` | Surfaced 13 institutional `docs/compound/` precursors (`confidence: high`), all mapped into `compound_refs` and unit safeguards. |

### Deduplicated Blocking `P1` Remediation Queue (Required for `revision: 2` Delta Pass)

1. **`P1-1` (`U2.1` — Strict TOON v4.4 vs Adaptive Fallback, `AnalyzeShape` Envelope Semantics & Parser Resource Bounds)**: Separate strict SPEC v4.4 `Encode`/`Decode` from adaptive projection (`EncodeAdaptive`/`DecodeAdaptive` with explicit whole-document or unambiguous `{...}`/`[...]` fallback), give `AnalyzeShape(v any) ShapeMetrics` an explicit return type that scores object-bearing arrays and homogeneous object maps without penalizing root envelope structs, split `WithMaxTabularDepth` (`4`) from `WithMaxInputDepth` (`64`), clamp `<= 0` limits to safe defaults, cap `[N]`/`[N:]` slice pre-allocation (`N <= len(raw)`, initial cap `<= 256`), and reject JSON `\uD800..\uDFFF` unpaired surrogates and duplicate sibling keys on `EncodeJSONBytes`/`EncodeJSONStream`.
2. **`P1-2` (`U2.2` — Single-Owner MCP Transport Wrapper & `D6` Default-Format Disposition)**: Keep `ops.ServeMCPWithOptions` as the sole JSON-RPC response writer, notification handler, `--idle-timeout` hook owner, and `-32601 NOT CALLABLE` authority via a synchronous `1 MiB`-bounded `io.ReadCloser`/`io.Writer` adapter; correlate `format == "toon"` strictly by non-notification request `id`; fail closed with `-32602` on non-string/invalid/conflicting `params.format` vs `arguments.format` only after verifying `spec.MCP` + active `--allow`; and add opt-in `--default-format json|toon` / `GSD_MCP_DEFAULT_FORMAT` (default `"json"` per `FM-3`, documented reconciliation with `D6`).
3. **`P1-3` (`U2.2` — Lossless Flag/Help/Exit-Code Forwarding in `runCheckpointWithFormat` & `runOpWithFormat`)**: Forward all non-`--format` tokens so forbidden flags (e.g., `checkpoint scan --origin`) still exit `2`, short-circuit `-h`/`--help`/`help` before injecting `--json`, encode `buf` only when `buf.Len() > 0` (preserving `SCAN_ERROR` exit `1` and `ScanExitBlocking == 3`), support `--format toon|json` on `gsd op list`, `gsd op allowlist`, and `gsd op [run]` (only when `!specHasParam(spec, "format")`), and document that `gsd harness verdict` requires `--json`.
4. **`P1-4` (`U2.2` — Handle-Pinned Contained File Read & `+1` Bounded `stdin` in `gsd format toon`)**: Use `ops.ReadContainedReviewFile(workspaceRoot, inputPath, MaxInputBytes)` (with pre-`EvalSymlinks` UNC/device/drive-relative/reparse check on `--workspace`, default `.`) rather than `ResolveContainedPath` + `os.Lstat`, and read `stdin` via `io.LimitReader(stdin, MaxInputBytes+1)` so `> 16 MiB` streams fail closed without silent newline truncation.
5. **`P1-5` (`U2.3` — Pure `ShapePure` vs Handle-Pinned Spill Adapter, `NavCap <= 2,400` Final Guarantee & Pointer-Free Refusal)**: Split `ShapePure` (zero I/O) from `Shape` (spill adapter); clamp `effectiveMaxTokens` to `[1, 2400]`; define inline failure-identifier retention when `go test` failures exceed `2,400` tokens so every non-bypassed `Result` satisfies both `len(Shaped) <= len(raw)` and `EstimateTokens(Shaped) <= 2400`; require pre-existing real `<workspace>/.gsd` with pre-`EvalSymlinks` root validation + `os.OpenRoot` + `backlogroot.IsSymlinkOrReparsePoint` + `ops.InspectRegularSingleLinkFile` + bounded `.gsd/runtime/logs/` quota (`MaxSpillFiles = 64`, `MaxTotalSpillBytes = 128 MiB`, `Options.DisableSpill`); and omit the spill-path footer whenever spill is skipped or fails (`Result.SpillErr != nil`).
