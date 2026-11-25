---
title: "Wave 2 Implementation Plan: Native Go TOON Serialization (SPEC v4.4), CLI/MCP TOON Projections & TokenMasterX Output Shaper"
description: "Focused, hardened Wave 2 implementation plan delivering zero-dependency Go TOON SPEC v4.4 encoding/decoding (internal/toon), opt-in --format toon CLI/MCP read projections plus gsd format toon pipe/file conversion, and TokenMasterX Lean-grounded one-shot output shaping (internal/outputshape)."
doc_type: "plan"
source: "docs/plans/2026-11-25-wave2-toon-and-output-shaper-plan.md"
date: "2026-11-25"
plan_id: "wave2-toon-and-output-shaper"
revision: 1
status: "draft"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
master_plan_path: "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
deliberation_path: "docs/decisions/2026-11-24-stage-ship-workflow-and-reference-integration-deliberation.md"
spec_path: "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
stash_entries:
  - "947C9FD0"
  - "E547CB70"
compound_refs:
  - "docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md"
  - "docs/compound/workflow-issues/publication-gate-and-custody-handoff-preflight-2026-11-05.md"
  - "docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md"
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
review_manifest: docs/reviews/2026-11-25-wave2-toon-and-output-shaper-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-11-25-wave2-toon-and-output-shaper-plan-review.md"
---

# Wave 2 Implementation Plan: Native Go TOON Serialization (SPEC v4.4), CLI/MCP TOON Projections & TokenMasterX Output Shaper

## Problem Frame

Wave 1 of the 4-wave Stage & Ship workflow refactor merged to `main` at `ba78d99` (PR `#119`), establishing artifact-aware `gsd test-graph` inner-loop testing, two-speed reviews (`rubber-duck` per task + cycle-end `Adversarial Review`), Schema `1.5.0` (`workflow.pr_mode: "combined" | "split"`), and semantic-only Git branch naming (`BRANCH_CONTAINS_BACKLOG_ID` / Rule `V13`).

However, two major per-turn token-amplification bottlenecks identified in `docs/decisions/2026-11-24-stage-ship-workflow-and-reference-integration-deliberation.md` and `docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md` (`§3.4`, `§3.5`) remain unresolved in the Go runtime:

1. **Verbose Structured JSON Payloads in LLM Context (`R-TOON` / `D6`)**: Every LLM-consumed read surface (`gsd gate dag-readiness`, `gsd gate pipeline-topology`, `gsd gate pre-review`, `gsd test-graph`, `gsd harness resolve`, `gsd routing resolve`, `gsd checkpoint scan`, `gsd mcp` tool responses, and `backlogit` JSON/JSONL outputs such as `.backlogit/stash.jsonl`) currently emits repetitive JSON object keys and multi-line indentation, wasting `40–55%` of structured-data tokens where `TOON` (`Token-Oriented Object Notation`, SPEC v4.4 in `references/toon`) expresses uniform arrays and keyed maps in a single header plus flat delimited rows.
2. **Unshaped Tool, Test & Search Output (`R-TOKENMASTERX` / `D5`)**: Verbose `go test` runs (dozens of passing `ok` / `=== RUN` / `--- PASS:` lines) and wide `grep`/`glob`/file-list outputs enter the agent transcript uncompacted, inflating every subsequent turn's billed input tokens. Meanwhile, naive post-hoc transcript rewriting busts provider prompt caches (`TokenMasterX` `Cache.shaping_prefix_stable`), and naive piece-by-piece truncation overflows token caps (`NavCap.uncut_overflow_attained` in `references/tokenmasterx/proofs/TokenMasterProofs/NavCap.lean`).

Wave 2 solves both problems natively in standalone Go (`go 1.24.0`, zero external Python/Node/WSL dependencies) across **three bounded implementation units** (`U2.1`, `U2.2`, `U2.3`) executed in `workflow.pr_mode: "combined"` on clean semantic branch `feat/toon-and-output-shaper`.

### Explicit Wave 2 Scope Boundary

* **In Scope (Wave 2 Only — 3 Units)**:
  * `U2.1`: Zero-dependency Go `TOON` SPEC v4.4 encoder/decoder and shape-adaptive uniformity guard (`internal/toon`).
  * `U2.2`: `--format toon|json` projections across the 7 `gsd` CLI read gates/commands, transport-level MCP `format: "toon"` projection in `gsd mcp` (preserving `gsd op allowlist` == `.mcp.json` parity without touching `.mcp.json`), and the `gsd format toon` stdin/file JSON & JSONL pipe converter (`internal/cli`).
  * `U2.3`: Deterministic `TokenMasterX` cache-safe one-shot output shaper (`internal/outputshape`) enforcing `Shaping.guard_never_expands`, `Folds.unfold_foldSearchChecked`, `Folds.unfoldPaths_foldPaths`, `go test` pass-collapse with 100% failure preservation, `NavCap <= 2,400` whole-string token cap, and workspace-contained `.gsd/runtime/logs/<sha256>.log` spill-on-truncation.
* **Strictly Out of Scope (Reserved for Waves 3 & 4)**:
  * Wave 3 surfaces: `internal/session` (`gsd session acquire/verify/resume/release` & `<= 320t` brief), `gsd workflow` CLI composites (`task-finish`, `pre-pr`), `gsd shipment close-bundle`, `compact-context --check`, and `internal/tokenomics` (`gsd tokenomics`).
  * Wave 4 surfaces: `STE-Pro-Max` static prompt diet, scoped `applyTo` narrowing, `--lean` agent `tools:` frontmatter pruning, `SkillC` pre-completion evidence gate, and `testdrive` capability-pack registration.
  * Source stash entries `947C9FD0` and `E547CB70` span Waves 1–4 and MUST remain active in `.backlogit/stash.jsonl` until Wave 4 closure.

---

## Requirements Trace

| Requirement / Check | Authoritative Source | Wave 2 Unit | Failure-First Verification (`saw_red` -> `green_after_red`) |
|---|---|---|---|
| `R-TOON` / `AC5` (Pure Go TOON SPEC v4.4 codec & shape-adaptive guard) | Product Spec `§1.4 AC5`, `§3.5.1`, `D6`; `references/toon/packages/toon/src/` | `U2.1` | `saw_red`: `./internal/toon` package absent. `green_after_red`: `go test -count=1 ./internal/toon/...` proves lossless JSON <-> TOON round-trips across inline arrays, uniform tabular arrays (`[N]{fields}:`), nested field groups (`f{a,b}`), keyed tabular maps (`[N:]{fields}:`), list fallback, and compact-JSON fallback (`uniformity < 0.60` or `depth > 4`), plus `>= 35%` byte and estimated-token reduction on `.backlogit/stash.jsonl` and `dag-readiness` fixtures. |
| `R-TOON` / `AC6` (`--format toon|json` across CLI read surfaces, MCP `format: "toon"`, & `gsd format toon`) | Product Spec `§1.4 AC6`, `§3.5.2`, `D6`; Master Plan `FM-3` | `U2.2` | `saw_red`: `--format toon` rejected with exit `2` on `dag-readiness`, `pipeline-topology`, `pre-review`, `test-graph`, `harness resolve`, `routing resolve`, and `checkpoint scan`; `gsd format toon` unknown command. `green_after_red`: `go test -count=1 ./internal/cli/... -run TestCLITOONFormatProjections` proves all 7 read commands + `gsd format toon` + `gsd mcp` `format: "toon"` emit valid TOON, keep `--json` byte-for-byte identical, preserve all exit codes (`0`/`1`/`2`/`3`), and keep `gsd op allowlist` == `.mcp.json` untouched. |
| `R-TOKENMASTERX` / `AC8` (Cache-safe one-shot output shaper `<= 2,400` tokens & workspace-contained spill) | Product Spec `§1.4 AC8`, `§3.4.3`, `D5`; `references/tokenmasterx/proofs/TokenMasterProofs/{Shaping,Folds,NavCap}.lean` | `U2.3` | `saw_red`: `./internal/outputshape` package absent. `green_after_red`: `go test -count=1 ./internal/outputshape/... -run TestOutputShaperNeverExpandsAndCapsTokens` (and full `./internal/outputshape/...`) proves `len(shaped) <= len(raw)`, `EstimateTokens(shaped) <= 2400` on truncated outputs, lossless `FoldSearch`/`FoldPaths` round-trips + `foldSearch_not_injective` refusal, `go test` pass-collapse with 100% failure-block preservation, and fail-closed containment on `.gsd/runtime/logs/<sha256>.log`. |

---

## Implementation Units

### Unit `U2.1`: Implement Zero-Dependency Go `TOON` Encoder/Decoder (`internal/toon`, SPEC v4.4)

* **Execution Posture**: `test-first` (`AC5`: author failing round-trip, conformance, edge-case, and fixture compression tests in `internal/toon/toon_test.go` before implementing `toon.go` and `uniformity.go`).
* **Files Affected (3 files — exact behavioral width budget)**:
  * `internal/toon/toon.go` (includes concise package-level GoDoc matching `internal/*` conventions; no separate `doc.go`)
  * `internal/toon/uniformity.go`
  * `internal/toon/toon_test.go`
* **Changes**:
  1. **Lossless JSON Data Model & Bounded Ingress (`internal/toon/toon.go`)**:
     * Use pure Go 1.24 standard library (`encoding/json` with `UseNumber()`, `bytes`, `strings`, `strconv`, `sort`, `unicode/utf8`); add zero third-party dependencies (`go.mod` unchanged).
     * Validate `utf8.Valid(raw)` before decoding JSON or TOON bytes and enforce `MaxInputBytes` (`16 << 20` default) and `MaxDepth` (`64`) so invalid UTF-8 never silently coerces to `U+FFFD` (`docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md`) and `NaN`/`±Inf` numbers fail closed with a typed error.
     * Represent JSON objects in an order-preserving `Object` (`[]Field{Key string, Value any}`) when parsed from JSON/TOON bytes (and sort plain `map[string]any` keys lexicographically when encoding in-memory Go maps) so `JSON -> TOON -> JSON` preserves exact key sets, `json.Number` numeric lexemes, booleans, `null`, strings, and arrays deterministically with canonical LF (`\n`) line endings.
     * Provide `Encode(v any, opts ...EncodeOption) ([]byte, error)`, `EncodeJSONBytes(raw []byte, opts ...EncodeOption) ([]byte, error)`, `EncodeJSONStream(raw []byte, opts ...EncodeOption) ([]byte, error)` (converting multi-line JSONL streams such as `.backlogit/stash.jsonl` into a single top-level array document, while passing single JSON values directly), `Decode(raw []byte, opts ...DecodeOption) (any, error)`, and `DecodeToJSON(raw []byte, opts ...DecodeOption) ([]byte, error)`.
  2. **TOON SPEC v4.4 Forms, Quoting & Strict Decoding (`internal/toon/toon.go`, grounded in `references/toon/packages/toon/src/`)**:
     * **Inline primitive arrays**: `key[N]: a,b,c` (or `[N]: a,b,c` at root; `key: []` / `[]` when `N == 0`).
     * **Uniform tabular arrays**: `key[N]{f1,f2,nested{a,b}}:` followed by `N` indented (`indentSize = 2`) delimiter-joined primitive rows when every element is a non-empty object with identical keys whose columns recursively classify as primitives or uniform non-empty nested objects (`extractTabularFields`).
     * **Keyed tabular maps**: `key[N:]{f1,f2}:` followed by `N` indented `entryKey: v1,v2` rows when an object contains `>= 2` entries whose values are uniform non-empty objects (`extractKeyedTabularFields`).
     * **List form (`- `)**: fallback list items (`- ` prefix, bare `-` for empty object element) when an array contains mixed shapes that remain within depth/uniformity bounds.
     * **Quoting & escaping parity (`validation.ts` / `string-utils.ts`)**:
       * Unquoted keys match `^[A-Za-z_][A-Za-z0-9_.]*$`; all other keys use double quotes with `\\`, `\"`, `\n`, `\r`, `\t`, and `\uXXXX` control-char (`0x00..0x1F`) escapes.
       * Unquoted string primitives are non-empty, have no leading/trailing ASCII space (`0x20`) or tab (`\t`), are not `true`/`false`/`null`, do not match numeric-like `^[+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?$`, contain no `:`, `"`, `\`, `[`, `]`, `{`, `}`, control chars `0x00..0x1F`, or active delimiter (`,`, `\t`, `|`), and do not start with `-`, `#`, or `U+FEFF` BOM.
       * Token trimming strips ASCII space `0x20` only (never `\t` or `U+00A0`); `\uXXXX` lone surrogates (`0xD800..0xDFFF`) are rejected fail-closed by `Decode`; `strict: true` (default) rejects mismatched `[N]`/`[N:]` row counts, mismatched `{fields}` cell counts, duplicate sibling keys, over-indented depth jumps, and trailing root garbage with a line-numbered `*DecodeError`.
  3. **Shape-Adaptive Uniformity Guard (`internal/toon/uniformity.go`)**:
     * Implement `AnalyzeShape(v any)` computing subtree nesting depth and object-field uniformity score (`[0.0, 1.0]`, measuring the share of object elements/entries sharing the dominant key-and-leaf-shape signature).
     * Enforce `MinUniformity = 0.60` (configurable via `WithMinUniformity`) and `MaxTabularDepth = 4` (configurable via `WithMaxDepth`): when a composite array/object subtree has `depth > 4` or an object-bearing collection has `uniformity < 0.60`, emit compact canonical single-line JSON (`json.Marshal` with `SetEscapeHTML(false)`) prefixed/embedded cleanly as a JSON fallback token (or root compact JSON when the root itself fails the guard), and support lossless `Decode` of both pure TOON and compact-JSON fallback subtrees.
* **Verification**:
  * `go test -count=1 ./internal/toon/...` (`AC5`): table-driven unit and golden tests covering all 4 SPEC v4.4 forms, `,`/`\t`/`|` delimiters, quoting/escaping/Unicode/BOM/lone-surrogate edge cases, strict decoder error line reporting, irregular/deep subtree compact-JSON fallback round-trips, invalid UTF-8 rejection, and a live repository fixture benchmark asserting lossless round-trip plus `>= 35%` byte and estimated-token (`(len+3)/4`) savings on `.backlogit/stash.jsonl` and a multi-task `dag-readiness` JSON payload.

---

### Unit `U2.2`: Wire `--format toon` Across `gsd` CLI Read Gates, MCP Projections & `gsd format toon` Pipe Adapter

* **Execution Posture**: `test-first` (`AC6`: author failing CLI/MCP/pipe projection tests in `internal/cli/toon_cli_test.go` before implementing `format_output.go` and `cli.go` wiring).
* **Dependencies**: `blocks` dependency on `U2.1` (`internal/cli` imports `github.com/softwaresalt/GSD/internal/toon`).
* **Files Affected (3 files — exact behavioral width budget & 100% `leaf-diff` complete)**:
  * `internal/cli/format_output.go`
  * `internal/cli/cli.go`
  * `internal/cli/toon_cli_test.go`
* **Changes**:
  1. **Shared Output-Format Parser & Byte-Identical `--json` Safeguard (`internal/cli/format_output.go`, `FM-3`)**:
     * Define `OutputFormat` (`FormatUnset`, `FormatJSON`, `FormatTOON`) and flag helpers accepting `--format <toon|json>` and `--format=<toon|json>`.
     * Fail closed with exit code `2` on missing `--format` argument, duplicate `--format`, unsupported format value, or conflicting `--json` + `--format toon`; treat `--json` + `--format json` as `FormatJSON`.
     * **Byte-Identical `--json` Invariant (`FM-3`)**: When `--json` (without `--format toon`) or `--format json` is passed, every command executes its existing JSON serializer untouched (preserving `Marshal` vs `MarshalIndent`, trailing `\n`, stderr diagnostics, and exact exit codes `0`/`1`/`2`/`3`). When `--format toon` is passed, encode the command's JSON document bytes via `toon.EncodeJSONBytes` and write LF-terminated TOON to `stdout`.
  2. **Wire `--format toon|json` Across All 7 Read Commands (`internal/cli/cli.go` + `internal/cli/format_output.go`)**:
     * `gsd gate dag-readiness` (`runGateDAGReadiness` in `cli.go`).
     * `gsd gate pipeline-topology` (`runGatePipelineTopology` in `cli.go`, preserving block/error exit codes).
     * `gsd gate pre-review` (`runGatePreReview` in `cli.go` — **Usage Compatibility Guard**: keep the exact substring `"gsd gate pre-review --base <ref> [--json]"` intact in `GateUsage` by appending `[--format toon|json]` after `[--json]`, preserving `TestGatePreReviewUsageSynopsisAndDeclaredModelFamiliesCatalogFallback` in `cli_test.go:1212`).
     * `gsd test-graph {build,select,run}` (`runTestGraph` in `cli.go`, preserving test-runner failure exit codes).
     * `gsd harness resolve` (`runHarnessResolve` in `cli.go`: accept `--json` OR `--format toon|json` as satisfying structured output mode, preserve `res.ExitCode` `0`/`1`/`2`, and keep `--help` line `"Usage: gsd harness resolve --workspace PATH --shipment ID --json"` intact for `internal/harnesssurfaces/verdict_test.go:118`).
     * `gsd routing resolve` (`runRouting` in `cli.go`: accept `--json` OR `--format toon|json` as satisfying structured output mode while preserving `routingUsage` on `--help` and exact exit codes).
     * `gsd checkpoint scan` (`case "checkpoint":` in `cli.go` delegating to `runCheckpointWithFormat` in `format_output.go`: intercept `scan` with `--format`, run `runCheckpoint([]string{"scan", "--json"}, &buf, stderr)` to preserve `checkpoint.ScanExitBlocking == 3` and all validation logic, and convert `buf` to TOON when `--format toon` is selected — leaving `internal/cli/checkpoint.go` and `internal/checkpoint/scan.go` untouched so `TestScanOriginIsNotAParameter` remains green).
  3. **Transport-Level MCP `format: "toon"` & `gsd op` Projection Without `.mcp.json` Drift (`internal/cli/format_output.go` + `runMCP` / `case "op":` in `cli.go`)**:
     * Do NOT add new `MCP: true` tools or mutate `ScanSpec().Params` (`gsd op allowlist` and `.mcp.json` `mcpServers.gsd.tools` remain `["checkpoint_scan", "review_record-result", "review_recover-recording"]`; `.mcp.json` is never touched).
     * In `runMCP` (`cli.go`), wrap `ops.ServeMCPWithOptions` via `serveMCPWithFormatProjection` (`format_output.go`): on JSON-RPC `tools/call` frames, inspect optional `params.format` or transport-only `params.arguments.format` (when the target `ops.OperationSpec` declares no `format` parameter); reject any value other than `"json"` or `"toon"` with JSON-RPC `-32602` (`Invalid params`); strip transport-only `arguments.format` before `ops.ServeMCPWithOptions` invokes `ValidateParams`; and when `format == "toon"`, rewrite `result.content[0].text` to `toon.EncodeJSONBytes(jsonResult)` while keeping `result.structuredContent` as the canonical typed `ops.OperationResult`.
     * Mirror `--format toon|json` in `runOpWithFormat` (`case "op":` in `cli.go`) for `gsd op [run] <ns> <op>` CLI parity.
  4. **`gsd format toon` Pipe & Contained-File Converter (`internal/cli/format_output.go` + `case "format":` in `cli.go`)**:
     * Support `gsd format toon [--input <path> | <path>]` (reading `stdin` when no file or `-` is given, or reading a workspace-contained regular file via `ops.ResolveContainedPath` + `os.Lstat` regular-file verification + single-open `os.SameFile` + `io.LimitReader` bounded to `16 MiB`, rejecting UNC/device paths, symlinks/junctions, and parent-traversal escapes fail-closed).
     * Invoke `toon.EncodeJSONStream` so both `.\.bin\backlogit.exe ... --format json | .\.bin\gsd.exe format toon` and JSONL streams (`Get-Content .backlogit/stash.jsonl | .\.bin\gsd.exe format toon` or `gsd format toon --input .backlogit/stash.jsonl`) emit compact TOON tables.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run TestCLITOONFormatProjections` (`AC6`) plus `go test -count=1 ./internal/cli/...`: verifies all 7 read commands in `--format toon`, byte-for-byte identity between pre-change and post-change `--json` outputs, exit code `2` on invalid/conflicting `--format` flags, exit code `3` preservation on `checkpoint scan --format toon` with blocking records, MCP `tools/call` `format: "toon"` projection + `gsd op allowlist` parity (`TestOpMCPParity`), and `gsd format toon` over JSON arrays, JSONL streams, invalid UTF-8/JSON errors, and symlink/traversal rejection.

---

### Unit `U2.3`: Implement `TokenMasterX` Cache-Safe One-Shot Output Shaper (`internal/outputshape`)

* **Execution Posture**: `test-first` (`AC8`: author failing Lean-theorem conformance, `go test` folding, token-cap, and containment tests in `internal/outputshape/shaper_test.go` before implementing `shaper.go`).
* **Dependencies**: None (`independent` of `U2.1` and `U2.2`; parallelizable in DAG Wave 1 alongside `U2.1`).
* **Files Affected (2 files — exact behavioral width budget)**:
  * `internal/outputshape/shaper.go` (includes concise package-level GoDoc matching `internal/*` conventions)
  * `internal/outputshape/shaper_test.go`
* **Changes**:
  1. **Pure Deterministic Shaping API & Token Counter (`internal/outputshape/shaper.go`)**:
     * Expose `Shape(raw string, opts Options) Result` (returning `Shaped string`, `Kind ToolKind`, `Folded bool`, `Truncated bool`, `SpillPath string`, `TokensBefore int`, `TokensAfter int`) alongside pure helpers `FoldSearch(text string) (string, bool)`, `UnfoldSearch(text string) string`, `FoldPaths(text string) (string, bool)`, `UnfoldPaths(text string) string`, `FoldGoTest(text string) (string, bool)`, and `EstimateTokens(text string) int`.
     * Implement `EstimateTokens(s string) int` as `(len(s) + 3) / 4` (`0` for `""`), which equals `ceil(utf8_bytes / 4)`: zero external vocabulary files required, O(1), and immune to the non-ASCII rune undercount noted in `references/tokenmasterx/proofs/TokenMasterProofs/NavCap.lean`.
     * Validate `utf8.ValidString(raw)` on entry: invalid UTF-8 or empty/`"Error"`-prefixed strings return `raw` unchanged (`v6_shaping.py` pass-through rule); explicit ranged/forced file reads (`Options.ExactRead == true`) also pass through unchanged.
     * Default `Options.MaxTokens <= 0` fail-safe to `DefaultMaxTokens = 2400` (`NavCap` ceiling; never unbounded per `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md`).
  2. **Lean-Grounded Lossless Folds & `go test` Compaction (`internal/outputshape/shaper.go`)**:
     * **`FoldSearch` / `UnfoldSearch` (`Folds.unfold_foldSearchChecked` in `Folds.lean` & `v6_shaping.py`)**:
       * Group `path:line:text` and `path-line-text` lines under one `path` header followed by `  {line}{sep} {text}` entries when `>= 2` lines fold and `len(folded) < len(raw)`.
       * Refuse to fold (`return "", false`) if any candidate path contains suspect characters (`["'=(){}<>]`, double spaces, leading whitespace) OR if any unowned plain line matches `^  \d+[:-] ` (`Folds.foldSearch_not_injective` ambiguity guard), guaranteeing `UnfoldSearch(folded) == raw`.
     * **`FoldPaths` / `UnfoldPaths` (`Folds.unfoldPaths_foldPaths` in `Folds.lean` & `v6_shaping.py`)**:
       * Group newline-separated slash/backslash path lists (`>= 3` path entries, followed only by optional `[...]` notices and trailing `\n`) by directory prefix (`head` or `.`) + `  {name}`, refusing internal empty lines or non-path lines so `UnfoldPaths(folded) == raw`.
     * **`FoldGoTest` (`go test` One-Shot Compactor)**:
       * Collapse passing package lines (`^ok  \t\S+\t...`), no-test lines (`^\?   \t\S+\t\[no test files\]`), and passing `=== RUN` / `=== PAUSE` / `=== CONT` / `--- PASS:` blocks into a deterministic single summary line (`ok <N> packages (<M> [no test files])`), while preserving **100% of failing test blocks** (`--- FAIL:`, buffered `=== RUN` log lines belonging to any failing test, `FAIL\t<pkg>`, build/vet errors, and panic/race stack traces) in original order.
  3. **Whole-String `NavCap <= 2,400` Truncation, Deterministic Spill & `Shaping.guard_never_expands` (`internal/outputshape/shaper.go`)**:
     * **Whole-String Token Cap (`NavCap.assemble_le` & `NavCap.uncut_overflow_attained`)**: When `EstimateTokens(candidate) > maxTokens`, assemble kept head/failure lines + omission/spill notice (`[... lines omitted (<total> tokens); full output: .gsd/runtime/logs/<sha256>.log]`) and measure `EstimateTokens` on the **entire joined output string** (never summing pieces separately), shrinking kept line count (`shrink`) and applying UTF-8-safe `4/5` prefix/tail slicing (`cutN`) if needed until `EstimateTokens(candidate) <= maxTokens`.
     * **Deterministic Cache-Safe Spill-on-Truncation Only**:
       * Write raw output to `.gsd/runtime/logs/<sha256_hex>.log` **only** when lossy truncation occurs, `opts.WorkspaceRoot != ""`, `len(raw) <= MaxSpillBytes` (`16 << 20`), and the final candidate passes `Guard` (so no orphan spill file is written if `Guard` rejects the candidate, and zero volatile timestamps/UUIDs ever appear in `Shaped`).
       * **Workspace Containment & Link Rejection**: Validate `opts.WorkspaceRoot` and `.gsd/runtime/logs/<sha256_hex>.log` via `ops.ResolveContainedPath` (rejecting UNC/device/cross-volume/traversal paths before touching target leaves), verify `.gsd`, `.gsd/runtime`, and `.gsd/runtime/logs` are real directories (never symlinks or Windows junctions/reparse points), reject any symlink/reparse/non-regular leaf via `os.Lstat`, create directories with `0o700`, and persist atomically via `ops.AtomicWriteFile` with `0o600` permissions (`docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md`, `docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md`).
     * **Final `Shaping.guard_never_expands` Check**: Accept `candidate` iff `candidate != raw && EstimateTokens(candidate) < EstimateTokens(raw) && len(candidate) <= len(raw) && jsonEscapedByteLen(candidate) <= jsonEscapedByteLen(raw)`; otherwise return `raw` verbatim.
* **Verification**:
  * `go test -count=1 ./internal/outputshape/...` (`AC8`, including `TestOutputShaperNeverExpandsAndCapsTokens`): table-driven and generated-input conformance tests covering `Shaping.guard_never_expands` (including tiny inputs and backslash/newline-heavy JSON wire strings), `Folds.unfold_foldSearchChecked`, `Folds.foldSearch_not_injective` refusal, `Folds.unfoldPaths_foldPaths`, `NavCap.uncut_overflow_attained` (`16`-byte header + `9,584`-byte body boundary -> `<= 2,400` tokens), `FoldGoTest` collapsing 40 passing packages to 1 line while preserving 100% of failing test names/locations/traces, deterministic cache-identical repeat runs, `MaxTokens <= 0` fail-safe default, invalid UTF-8 pass-through, and symlink/junction/traversal fail-closed spill rejection.

---

## Dependency Graph

```mermaid
graph LR
  U21["U2.1: internal/toon SPEC v4.4 Encoder/Decoder & Uniformity Guard"] --> U22["U2.2: CLI/MCP --format toon & gsd format toon Adapter"]
  U23["U2.3: internal/outputshape TokenMasterX <=2,400t Shaper"]
```

* **Wave 1 (Parallel Ready Set)**: `U2.1` and `U2.3` touch disjoint new packages (`internal/toon` vs `internal/outputshape`) with zero shared files and zero dependency edge between them.
* **Wave 2 (Dependent Consumer)**: `U2.2` (`internal/cli`) has a single `blocks` dependency on `U2.1` (`internal/toon`).
* **Acyclicity & File-Budget Disjointness**: `0` cycles; `U2.1` (3 files), `U2.2` (3 files), and `U2.3` (2 files) are 100% file-disjoint (`8` total files, max `3` files per task, satisfying `ART-02` `defaultMaxFilesPerTask = 3` without exemptions).

---

## Decisions and Rationale

1. **Pure Go Standard Library for `internal/toon` (`Zero External Dependencies`)**:
   * *Decision*: Implement TOON SPEC v4.4 directly over Go stdlib (`encoding/json`, `strconv`, `strings`, `unicode/utf8`) rather than shelling out to `@toon-format/cli` (`npx`/Node) or adding external Go modules.
   * *Rationale*: Preserves GSD Core Rule 1 (standalone `.bin/gsd.exe` sandbox portability across Windows/macOS/Linux), avoids subprocess latency, and leaves `go.mod` untouched so `gsd test-graph` inner-loop runs never trigger a root-manifest `FullSuiteFallback`.
2. **Transport-Level MCP `format: "toon"` Wrapper & `runCheckpointWithFormat` Inside `internal/cli`**:
   * *Decision*: Handle `--format toon|json` for `checkpoint scan` and `gsd mcp` `tools/call` inside `internal/cli/format_output.go` + `internal/cli/cli.go` rather than mutating `checkpoint.ScanSpec().Params` or adding new `MCP: true` operations.
   * *Rationale*: (a) `internal/checkpoint/scan_test.go:191` (`TestScanOriginIsNotAParameter`) explicitly locks `len(ScanSpec().Params) == 0`; (b) `.mcp.json` is a Part B dirty foreign file in the working tree and `TestOperationSubstrateActivationContract` requires `ops.DefaultRegistry().ProjectionAllowlist()` to match `.mcp.json` `mcpServers.gsd.tools` verbatim; and (c) keeping all CLI/MCP projection wiring in `internal/cli/{format_output.go,cli.go,toon_cli_test.go}` keeps `U2.2` strictly within `ART-02`'s 3-file width cap and `leaf-diff` bounds.
3. **Deterministic Content-Hash Spill Path & Whole-String `NavCap` Measurement in `internal/outputshape`**:
   * *Decision*: Measure `EstimateTokens` over the complete rendered string (including any omission/spill footer) before accepting a candidate, and name spill files `.gsd/runtime/logs/<sha256_hex>.log` written only when truncation occurs and `Guard` accepts the candidate.
   * *Rationale*: Directly enforces `NavCap.uncut_overflow_attained` (`NavCap.lean`) so header+footer joins never slip past `2,400` tokens, and guarantees zero volatile timestamps/nonces enter shaped tool outputs (`Cache.shaping_prefix_stable`).

---

## Risks and Caveats

* **Risk 1 — Subtle `--json` Wire-Contract Drift Breaking Existing Callers or Contract Tests**:
  * *Mitigation*: `--json` without `--format toon` executes the exact existing serialization branch untouched; `GateUsage` preserves `"gsd gate pre-review --base <ref> [--json]"` as an exact substring (`cli_test.go:1212`), and `runHarnessResolve` / `runRouting` preserve their exact `--help` strings (`verdict_test.go:118`).
* **Risk 2 — Ambiguous Unfolding or Over-Encoding Irregular JSON Trees in TOON**:
  * *Mitigation*: `U2.1` enforces `uniformity >= 0.60` and `depth <= 4` in `uniformity.go`, falling back to single-line compact JSON for irregular/deep subtrees, while `U2.3` enforces `Folds.foldSearch_not_injective` refusal whenever an unowned plain line starts with `  <digits>:` or `  <digits>-`.
* **Risk 3 — Symlink, Windows Junction, or UNC Escape via `gsd format toon` Input Path or `.gsd/runtime/logs/` Spill**:
  * *Mitigation*: Both `U2.2` (`gsd format toon --input`) and `U2.3` (`internal/outputshape` spill writer) route paths through `ops.ResolveContainedPath`, verify `.gsd/runtime/logs` ancestor directories are real directories (not symlinks or Windows reparse points), reject non-regular leaves via `os.Lstat`, bound reads/writes to `16 MiB`, and test symlink/traversal rejection explicitly.

---

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — adds opt-in `--format toon|json` flags across 7 `gsd` CLI read commands, transport-level `format: "toon"` support on `gsd mcp` `tools/call` and `gsd op`, the new `gsd format toon` subcommand, and exported Go packages `internal/toon` and `internal/outputshape` (no JSON Schema files under `schemas/` are modified).
* **security, auth, permission, or compliance-sensitive behavior**: **present** — `gsd format toon` reads caller-specified workspace files and `internal/outputshape` writes truncated raw tool output to `.gsd/runtime/logs/<sha256>.log`, requiring strict workspace path containment, symlink/reparse-point rejection, `16 MiB` size caps, and `0o700`/`0o600` permissions.
* **migration, backfill, destructive data/config action, or irreversible step**: **absent** — all persisted backlog, checkpoint, config, and closure artifacts remain canonical JSON/YAML; `--format toon` is strictly an opt-in read projection.
* **external integration, operator checkpoint, or external dependency**: **absent** — implemented 100% in Go standard library + existing `internal/ops` primitives with zero new external packages or network calls.
* **high runtime, rollout, or rollback risk**: **absent** — additive packages (`internal/toon`, `internal/outputshape`) and opt-in `--format` CLI/MCP flags leave default human and `--json` machine execution paths unchanged.

Requires plan hardening: yes

## Plan Hardening (`P-006`)

### 1. Pre-Mortem Failure Modes & Embedded Safeguards

* **`FM-W2-1` (`--format toon` Alters `--json` Output or Usage Assertions)**:
  * *Safeguard*: `U2.2` isolates TOON encoding behind `format == FormatTOON`; `TestCLITOONFormatProjections` asserts byte-for-byte equality between `--json` and `--format json` across all 7 commands, verifies exit `2` on `--json --format toon`, and runs full `go test -count=1 ./internal/cli/...` to keep `cli_test.go:1212` and `verdict_test.go:118` green.
* **`FM-W2-2` (MCP `format: "toon"` Breaks `.mcp.json` Allowlist Parity or `ScanSpec` Zero-Param Lock)**:
  * *Safeguard*: `U2.2` keeps `ops.DefaultRegistry().ProjectionAllowlist()` (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`) and `checkpoint.ScanSpec().Params` (`len == 0`) completely unchanged, handling `format: "toon"` at the `gsd mcp` JSON-RPC transport wrapper in `internal/cli/format_output.go` while leaving `.mcp.json` untouched.
* **`FM-W2-3` (JSON Float64 Precision Loss or Invalid UTF-8 Key Collision in `internal/toon`)**:
  * *Safeguard*: `U2.1` rejects `!utf8.Valid(raw)` prior to decoding and uses `json.Decoder` with `UseNumber()` plus order-preserving `Object` slices so 64-bit integer IDs, exact decimal lexemes, and distinct UTF-8 keys survive `JSON -> TOON -> JSON` without coercion.
* **`FM-W2-4` (Output Shaper Expands Short Output or Leaks Outside Workspace on Symlinked `.gsd/runtime`)**:
  * *Safeguard*: `U2.3` applies `Shaping.guard_never_expands` (`cand != raw && EstimateTokens(cand) < EstimateTokens(raw) && len(cand) <= len(raw) && jsonEscapedByteLen(cand) <= jsonEscapedByteLen(raw)`) as the final gate *before* committing any spill file, and validates `.gsd`, `.gsd/runtime`, and `.gsd/runtime/logs` against symlinks/reparse points via `ops.ResolveContainedPath` + `os.Lstat` + `ops.AtomicWriteFile` (`0o600`).
* **`FM-W2-5` (`leaf-diff` Surface Violation During Ship Task Execution)**:
  * *Safeguard*: Every file created or modified by `U2.1` (`3` files), `U2.2` (`3` files), and `U2.3` (`2` files) has been verified against the live `internal/` package layout and call graph so zero undeclared files need edits during Ship.

### 2. Explicit `ProposedAction` / `ActionRisk` Ledger (`strict-safety`)

| ID | ProposedAction Summary | Targets | ActionRisk | Rollback Path |
|---|---|---|---|---|
| `PA-W2-1` | Create pure-stdlib Go `TOON` SPEC v4.4 encoder/decoder and shape-adaptive uniformity guard | `internal/toon/{toon.go,uniformity.go,toon_test.go}` | `low` | Additive internal package; `git revert` commit or omit `--format toon` |
| `PA-W2-2` | Wire opt-in `--format toon\|json` on 7 CLI read commands + transport-level MCP `format: "toon"` + `gsd format toon` pipe/file converter | `internal/cli/{format_output.go,cli.go,toon_cli_test.go}` | `moderate` | Callers continue using `--json` (byte-identical); `git revert` `U2.2` commit cleanly |
| `PA-W2-3` | Create `TokenMasterX` cache-safe one-shot output shaper (`<= 2,400` tokens) with workspace-contained `.gsd/runtime/logs/<sha256>.log` spill writer | `internal/outputshape/{shaper.go,shaper_test.go}` | `moderate` | Additive internal package writing only to gitignored `.gsd/runtime/logs/` under `ops.ResolveContainedPath`; `git revert` `U2.3` commit |

---

## Runtime Verification and Closure

| Unit | Runtime Surface Changed? | Required Runtime Verification Before Wave 2 Closure | Operational Closure Artifact & Signals (`docs/closure/`) |
|---|---|---|---|
| `U2.1` | Indirect library (`internal/toon` consumed by `U2.2`) | `go test -count=1 ./internal/toon/...` verifying SPEC v4.4 round-trip fidelity and `>= 35%` byte/token reduction on live `.backlogit/stash.jsonl` | Recorded in Wave 2 closure report: round-trip `0` diffs, measured `.backlogit/stash.jsonl` compression ratio |
| `U2.2` | **Yes** (`gsd` CLI `--format toon` on 7 read commands, `gsd format toon`, and `gsd mcp` `format: "toon"`) | Live CLI smoke probes: pipe `.backlogit/stash.jsonl` and `gsd gate dag-readiness --json` through `gsd format toon`; run `gsd gate dag-readiness --format toon`, `gsd test-graph select --format toon`, `gsd harness resolve --workspace . --shipment <id> --format toon`, `gsd routing resolve --workspace . --site stage --format toon`, and `gsd checkpoint scan --format toon`; confirm `--json` outputs are byte-identical and `gsd op allowlist` matches `.mcp.json` | Healthy signal: `0` `--json` regressions, `35–55%` smaller TOON payloads, `0` `.mcp.json` drift; Rollback trigger: any `--json` consumer parse failure or exit-code regression; Owner: Ship / repository operator; Validation window: CI + Wave 3 dogfood execution |
| `U2.3` | Indirect runtime library (`internal/outputshape`, wired into `gsd workflow` composites in Wave 3) | `go test -count=1 ./internal/outputshape/...` verifying `len(shaped) <= len(raw)`, `EstimateTokens(shaped) <= 2400`, `100%` failing-test retention, and contained `.gsd/runtime/logs/<sha256>.log` spill behavior | Healthy signal: `0` output expansions, `<= 2,400t` cap held across boundary fixtures, `0` containment escapes; Stash retention check: `947C9FD0` and `E547CB70` verified still active in `.backlogit/stash.jsonl` (retired at Wave 4 closure only) |

## Plan Review

Review pass 1: **FAIL** (plan revision 1). See `docs/reviews/2026-11-25-wave2-toon-and-output-shaper-plan-review.md`.
