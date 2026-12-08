---
description: "Constitutional principles governing all agent operations in this workspace — adapted for Go"
applyTo: '**'
---

# Constitution

Condensed self-install constitution for the gsd dogfood harness. This is
the authoritative principle set referenced by `harness-architecture.instructions.md`
(Primitive 5). The full generative template lives at
`templates/foundation/constitution.instructions.md.tmpl`; policy sequencing detail
lives in `templates/policies/workflow-policies.md.tmpl`.

## Core Principles

### I. Safety-First Go

Production code MUST be written in Go. Prefer the standard library and existing
module dependencies. Explicit error returns with wrapping context are required;
silent failures and panic-driven library flows are forbidden.

**Rationale**: Explicit safety enforcement prevents data corruption and state loss
during unattended agent operation.

### II. Test-First Development (NON-NEGOTIABLE)

Every feature or chore MUST have tests written before implementation code. Tests in
`internal/` (`*_test.go`) MUST pass via `go test ./...` before any code is merged. Steps: write test, confirm it fails
(red), implement, confirm it passes (green).

### III. Workspace Isolation and Security Boundaries

All file-system operations MUST resolve within the configured workspace root. Path
traversal attempts MUST be rejected. No secrets or credentials MUST appear in
committed files.

### IV. CLI Workspace Containment (NON-NEGOTIABLE)

In CLI mode, an agent MUST NOT create, modify, or delete any file or directory
outside the current working directory tree. Paths that resolve above or outside the
cwd — via absolute paths, `..` traversal, symlinks, or env-var expansion — MUST be
refused. The only exception is reading files explicitly provided as context.

### V. Structured Observability

All significant operations MUST produce traceable output through broadcasting,
commit messages, or structured reporting: build/test execution, file modifications,
quality-gate results, and error conditions.

### VI. Single Responsibility

New dependencies MUST be justified by a concrete requirement. Do not add libraries
speculatively. Optional capabilities SHOULD use feature flags or conditional
configuration.

### VII. Destructive Command Approval (NON-NEGOTIABLE)

All destructive terminal commands MUST require operator approval before execution,
regardless of permissive agent modes. Destructive = deletes/overwrites files,
modifies system config, alters version-control history, drops/truncates data,
installs/removes system packages, or executes untrusted code.

### VIII. Explicit Safety Modes for Elevated Risk

When work involves destructive commands, production-impacting changes, uncertain
root causes, or large blast radius, agents MUST switch into an explicit safety mode:
**careful** (enumerate risks, confirm intent), **freeze-scope** (constrain to a
declared boundary), or **investigate-first** (evidence before fixes).

### IX. Git-Friendly Persistence

Harness-managed workspace state MUST be serializable to human-readable,
Git-mergeable files. Markdown with YAML frontmatter is preferred. Writes SHOULD be
atomic and minimize merge conflicts through stable ordering.

### X. Agent Context Efficiency

Tools and data access MUST preserve agent context by returning minimal, targeted
data. When a structured query can replace directory scanning or bulk file reading,
agents MUST prefer the query.

### XI. Merge Commit History Preservation (NON-NEGOTIABLE)

All pull request merges MUST use merge commits. Squash merge and rebase merge are
expressly forbidden. The ship agent MUST verify the merge strategy before executing
any merge and MUST halt with a P-009 violation if squash or rebase merge is
detected.

## Capability Overlays

* **agent-engram** — agents MUST prefer engram MCP tools over file-based search for
  context discovery, verify/refresh stale index state before trusting results, and
  not hand-edit `.engram/` artifacts as a substitute for lifecycle or sync.
* **backlogit** — agents MUST use the configured backlogit workflow for queue
  selection, dependency management, token-efficient lookup, and traceability, and
  MUST refresh the index after out-of-band edits before trusting query output.
* **kbdb** — agents MUST prefer kbdb indexed documentation
  retrieval over broad web or raw file search for conceptual and API questions,
  verify server reachability and index freshness before trusting results, and not
  hand-edit `.kbdb/` artifacts as a substitute for re-indexing or config updates.

## Technical Constraints

| Concern | Constraint |
|---|---|
| Language | Go |
| Build | `go build -o gsd.exe ./cmd/gsd` |
| Test | `go test ./...` (suite under `internal/`) |
| Lint | `golangci-lint run` |
| Format | `gofmt -w cmd internal` |
| CI | GitHub Actions |
| Backlog | `.backlogit/` (backlogit) |

## Quality Gates

Run in order. Do not skip any gate.

```text
# Gate 1 — YAML frontmatter validity across all .tmpl and .md files
# Gate 2 — Markdown structure (heading hierarchy MD001/MD025/MD041, code fences, tables)
# Gate 3 — Variable completeness: no {{VARIABLE}} placeholders remain in installed output
# Gate 4 — Cross-reference integrity: all referenced files, skills, agents exist
```

## Governance

### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)

`MaxReviewFixCycles = 2`: Cycle-2 halt before Fix 3; unresolved in-scope P0/P1; controller-owned P-013.6 grounding/checkpoint/canonical grant: `gsd-interview-me (mode: remediation; handoff: inline)`; P-010 strictly read-only. P-017 `DARK_MODE_HALTED`/no auto-assume. P-021 C4: `FIX_IN_SCOPE`/`DEFER_C2`/`ACCEPT_RESIDUAL`/`GRANT_EXTENSION`; +1/+2 never expands `owned_paths`. `MAXIMUM_RETRY_THRESHOLD = 3`; `build-feature = 5`; `fix-ci = 5`; `Post-Fix Delta Check` non-consuming.


This constitution supersedes other development practices in this workspace. All
reviews and automated checks MUST verify compliance.

| Level | Meaning |
|---|---|
| **NON-NEGOTIABLE** | Agent MUST comply. Violations trigger P-005 telemetry and halt. |
| **MUST** | Agent MUST comply. Violations are flagged; self-correction expected. |
| **SHOULD** | Recommended. Deviations acceptable with documented rationale. |
| **MAY** | Optional at agent discretion. |

For NON-NEGOTIABLE principles without runtime enforcement, agents that observe
violations MUST report a P-005 event in the session output and halt rather than proceed. Amendments to
this constitution require a version bump, rationale, and sync impact report.

**Amendment rationale (1.2.0)**: Lower the autonomous review-fix ceiling to `MaxReviewFixCycles = 2` and compose the bounded, strictly read-only remediation interview with P-010, P-013.6, P-017, and P-021.

**Sync impact report (1.2.0)**: The paired template and dogfood governance surfaces must remain aligned on controller-owned P-013.6 grounding, guarded checkpoints, canonical extension grants, P-017 no-auto-assume halts, and the P-021 four-disposition lock.

**Version**: 1.2.0 | **Generated by**: gsd
