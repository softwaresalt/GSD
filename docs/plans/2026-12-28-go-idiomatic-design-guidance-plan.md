---
title: "Go idiomatic design guidance"
doc_type: plan
plan_id: go-idiomatic-design-guidance
revision: 2
date: 2026-12-28
source_stash_id: 3DF4EB99
source: docs/decisions/2026-12-28-go-idiomatic-design-guidance-deliberation.md
workflow:
  pr_mode: combined
skip_plan: false
skip_review: false
review_manifest: docs/reviews/2026-12-28-go-idiomatic-design-guidance-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-12-28-go-idiomatic-design-guidance-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-12-28-go-idiomatic-design-guidance-plan-review.md"
---

# Go Idiomatic Design Guidance

## Problem Frame

Add the requested Go design principles to the existing Go instruction template
and generated mirror. This is a product instruction change, not a refactor of
GSD's Go implementation or a new architecture mandate.

Source decision:
`docs/decisions/2026-12-28-go-idiomatic-design-guidance-deliberation.md`.

## Requirements Trace

| ID | Requirement | Implementation and acceptance |
|---|---|---|
| R1 | Small consumer-side interfaces, interface segregation | Define narrow interfaces where consumed for real needs; prefer concrete types until a boundary warrants an interface; avoid an interface for every struct (AC1) |
| R2 | Accept interfaces, return structs | Explain it as a guideline for real consumer dependencies, not a ban on intentional interface-returning APIs (AC1) |
| R3 | Composition, embedding and SOLID | Small cohesive responsibilities; compose/delegate rather than mimic inheritance; embedding promotes fields/methods but is not subtype inheritance or virtual dispatch; preserve contracts when substituting implementations (AC1) |
| R4 | Dependency inversion and layering | Keep package imports acyclic and directed inward; policy does not import infrastructure; outer adapters satisfy consumer-owned ports, without mandated directory scaffolding (AC1) |
| R5 | Hexagonal boundaries | Ports/adapters only for real I/O or substitution seams; do not add layers speculatively (AC1) |
| R6 | Explicit constructor DI | Pass required typed dependencies explicitly; avoid service locators, DI containers and global mutable dependencies (AC1) |
| R7 | Functional options | Use only for actual optional configuration; required dependencies remain constructor arguments; prefer a plain constructor/config struct for simple cases (AC1) |
| R8 | Product integrity and bounded growth | Preserve existing guidance/frontmatter, no new variables, valid Markdown, LF, generated mirror/checksum and bundle parity; target at most 2,000 GSD tokens total (AC2–AC4) |

## Implementation Units

### U1 — Add bounded Go design guidance and conformance coverage

Size: **M** (four tracked files including verification and generated luggage).
Complexity: **low** (well-understood prose and existing rendering seams).
Human-equivalent effort: **90–110 minutes**, below two hours. Single domain:
Go instruction-template conformance; no CLI or schema implementation.
This is not a homogeneous mechanical rename batch.

Primary passengers:

- `templates/instructions/technology-go.instructions.md.tmpl`
- `internal/verifyworkspace/go_instruction_guidance_test.go`

Generated luggage:

- `.github/instructions/go.instructions.md`
- `.gsd/harness-manifest.yaml`

Ignored runtime output, never staged:

- `.bin/gsd-assets.zip`
- `.bin/gsd.exe` (Ship's rebuilt executable)
- `.gsd/staging/go-idiomatic-design-guidance/` (bounded render fixture if needed)

No production Go source is owned. No existing exact-stem colocated test is
paired with the `.tmpl` file; the new conformance test is explicitly owned.
Declare exactly `harness-surface:none` on the task; the feature has no surface
label. This is not a docs-only route candidate. Harness-architect, not Stage,
chooses any route label.

#### Execution Posture

Test-first. Ship writes table-driven tests in the existing `verifyworkspace`
test package using current repository-root/fixture conventions. Assert the
semantic clauses in R1–R7, their simplicity caveats, unchanged baseline sections,
frontmatter/Markdown/variable integrity, rendered parity and the Go manifest
entry's checksum. Keep wording assertions narrow rather than snapshotting the
whole document. Maximum four cohesive test scenarios, with table rows for topics.

Run `go test ./internal/verifyworkspace -run TestGoInstructionGuidance -count=1`
and record RED because the current instruction lacks the requested clauses,
not because of a test compile failure. Then add approximately two level-two
sections, with concise bullets rather than a long example program.

After the bounded change, run the targeted tests again and record GREEN.
Run existing renderer tests in `internal/verifyworkspace` and the repository
verification/CI checks required by Ship. Stage runs no build/test/linter.

#### Regeneration and Foreign Configuration

Ship first builds `go build -o .bin/gsd.exe ./cmd/gsd` and performs read-only
`.\.bin\gsd.exe render-self --workspace . --check --json`.
Only use a root write if its complete proposed tracked output set is within the
task's File Budget. Never write and later undo outside-budget outputs.

Pre-existing dirty model-routing config currently causes twelve unrelated
installed-artifact changes. Therefore the expected safe path is an ordinary
workspace-contained render fixture under the ignored staging directory, NOT a
Git worktree or another branch:

1. Use the actual edited Go template; take required renderer inputs from
   committed repository state, never overwrite or stage the operator's config.
2. Limit the fixture manifest inventory to the Go instruction entry. Invoke the
   rebuilt local executable with `render-self --workspace <fixture> --no-bundle`.
3. Publish only the generated Go mirror and its checksum into the Go entry of
   the root manifest. Preserve every other root manifest field, including the
   committed config/profile hashes and unrelated artifact checksums. Do not
   replace the root manifest with the reduced fixture manifest.
4. Refresh the ignored root asset bundle with the supported local `gsd bundle`
   build operation. Confirm its Go template and mirror entries match the owned
   files. Do not commit the bundle or executable.
5. Run fixture `render-self --check --no-bundle` for zero Go drift. Root
   `render-self --check` may still report the documented pre-existing unrelated
   routing drift; compare with the intake baseline and require no Go drift and
   no newly introduced unrelated tracked drift. Global zero-drift is not claimed.

No renderer source, config, routing artifact, or installed agent modification is
authorized. If bounded regeneration cannot be completed, stop rather than widen
the File Budget.

#### Objective Acceptance Checks

- **AC1:** Targeted conformance tests pass and cover R1–R7 plus conditional use,
  no speculative abstraction and embedding-not-inheritance cautions.
- **AC2:** Template and generated mirror have valid YAML frontmatter and
  Markdown heading hierarchy, LF/no BOM, no unresolved/new variables; existing
  baseline sections and links remain. No install variable-table edit is needed.
- **AC3:** Generated Go mirror and root Go manifest checksum agree on canonical
  LF bytes; isolated renderer check reports no drift; ignored bundle's Go entries
  agree. Only the Go manifest entry changes, not routing hashes or other entries.
- **AC4:** `.\.bin\gsd.exe tokenize --input
  templates\instructions\technology-go.instructions.md.tmpl --budget 2000
  --format toon` succeeds; tracked implementation diff is a subset of the four
  owned paths. The ceiling is a new bounded editorial acceptance target, not an
  existing repository cap.

## Dependency Graph

One unit, one wave, no artificial `blocks` chain. No dependency on unrelated
`256-S` or historical closure records. Test RED precedes template edits inside U1.
No subtasks are needed for this cohesive task.

## Decisions and Rationale

- Keep advice Go-specific, conditional, small, and consistent with
  `.github/instructions/coding-discipline.instructions.md`.
- No new variables, module dependencies, examples package or architecture
  scaffolding; avoid speculative interfaces and optionality.
- Use the generated template source as authority, with a bounded fixture to
  avoid publishing unrelated dirty routing state.
- Assemble exactly one new shipment with this feature first and U1 second.
  Bind `feat/go-idiomatic-design-guidance` using the sanctioned
  `gsd shipment bind-branch` fallback after inspecting `resolution_source`.

## Learnings and Evidence

Carry forward raw-byte/LF checksum handling from
`docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md`,
renderer grounding from
`docs/compound/2026-10-25-ship6-renderer-derisking-findings.md`, and explicit
fail-closed branch resolution from
`docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md`.
Engram remains degraded; KBDB is disabled. Exact-path reads/literal searches
are the declared internal-only fallback.

Intake root-render drift: `_stage`, `_ship`, `_orchestrator`, auto-mergeinstall,
auto-tune, escalation-protocol, security-reviewer, security-lens-reviewer,
evidence-consistency-reviewer, rubber-duck, adversarial-review instruction and
agent, manifest, and ignored bundle. None of the twelve unrelated instruction/
agent artifacts is admitted to U1.

## Risks and Caveats

Abstraction cargo-culting is mitigated by explicit real-need qualifiers.
Over-prescriptive interface-return rules are mitigated by documenting exceptions.
Embedding misunderstandings are mitigated by the delegation/substitution caveat.
Token growth is bounded by AC4. Unrelated regeneration drift is bounded before
any write. Do not repair historic DOC-01 closure defects surfaced by broad
pre-review; they are outside this entry and not predecessors.

## Plan Hardening Signals

- Public API/schema/contract change: absent; guidance only, no API signatures.
- Security/auth/permission-sensitive behavior: absent.
- Migration/destructive data/config action: absent; no operator config mutation.
- External integration/operator checkpoint: absent for implementation; merge
  remains explicitly operator-approved.
- Runtime/rollback blast radius: low, but generated output coupling and foreign
  config drift warrant bounded hardening.

Requires plan hardening: yes.

## Plan Hardening

Protected invariants: four tracked owned paths only; retain all foreign raw bytes,
existence and modes; preserve committed routing/config hashes; no new variables;
test-first; exactly one unclaimed shipment; no auto-merge authorization.

Ship selects **freeze-scope** before regeneration: only the four tracked owned
paths and enumerated ignored runtime outputs may be changed. Before invoking
terminal generation/build commands that overwrite existing outputs, Ship obtains
and records explicit operator approval for those bounded overwrite targets.
If equivalent specific approval is already recorded by the operator, cite it;
otherwise ask at execution time. Ordinary editorial autopilot authority is not
treated as destructive-command approval. Stage performs no such commands.
Missing approval blocks generation, not Stage planning or queued assembly.

ProposedAction: summary=regenerate only Go guidance; targets=the Go mirror and
Go manifest entry plus ignored bundle; change_kind=generated instruction update;
rollback=restore this shipment's four-file change set using a new approved revert
commit, leaving foreign config/stash/checkpoints untouched;
approval_required=true for terminal overwrites of existing outputs.
ActionRisk: low. ActionResult: planned.

Ship owns monitoring and rollback: before PR readiness, inspect the generated
Go diff and conformance results; stop on missing caveats, checksum mismatch,
over-budget tokens or outside-budget output. Revert only the shipment's change
set if bad advice is discovered after release; no history rewrite.
Merge/revert execution approval follows normal policy, not this planning record.

Review capability: all always-on personas, Architecture Strategist and conditional
Agent-Native Parity Reviewer are selected. Security Lens is not triggered.
Persist literal `dispatch_mode:` and `decision:` through the atomic recorder.
Maximum one full review plus one targeted P0/P1 delta pass.

## Runtime Verification and Closure

No CLI/API/browser/background runtime behavior changes. Verify the agent-facing
instruction surface, template rendering, canonical checksum and bundle parity.
Ship records an in-branch closure artifact with Go guidance verification,
pre-existing routing drift distinguished from new drift, rollback trigger and
Ship ownership; no separate closure PR in combined mode.

## Release and Handoff

`workflow.pr_mode: combined` (`74AF1E14`): one shipment, one semantic `feat/`
branch, one Draft PR, in-branch close-bundle, `gh pr ready`, one merge commit.
Stage commits only planning/backlog artifacts on that branch. A fresh Ship
session uses the supported `gsd ship start` intake, not a Stage claim or lease;
Ship owns implementation, tests/build, PR, closure and approved merge. Preserve
operator config edits and foreign checkpoints/memory/engram state.

## Plan Review

dispatch_mode: multi-agent
decision: PASS

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-12-28-go-idiomatic-design-guidance-plan-review.md`.
