---
title: "Guarded checkpoint producer: fail closed on links and unreadable stores, resolve executables before the exec guard, keep schemas/ schema-shaped"
source: docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md
doc_type: learning
---

# Guarded checkpoint producer: fail closed on links and unreadable stores, resolve executables before the exec guard, keep schemas/ schema-shaped

**Date**: 2026-10-28
**Context**: Shipment `180-S` / feature `172-F` (`internal/checkpoint`), local review and Copilot findings.

## Lessons

* **Scans must not equate "could not look" with "empty"**: treat only a genuinely missing store as an empty corpus.
  An inspection error, a non-directory, or a symlink/reparse-point store is a scan error (fail closed), and a link
  inside the store is a blocking record. `filepath.WalkDir` never follows links, so a skipped link is a silently
  unexamined record.
* **Read once, classify those bytes**: a bounded read followed by a second unbounded `os.ReadFile` classifies bytes
  the bounds never saw. Open once, check `os.SameFile` against the `Lstat` result, then read under `io.LimitReader`.
* **Exec guard sees the literal `argv[0]`**: `exec.Command("backlogit")` can resolve through `PATHEXT` to a
  `.cmd` shim that starts `cmd.exe`. Resolve with `exec.LookPath` first and give the guard the resolved path.
* **A JSON null is absent for historical records**: pre-contract writers serialised unset fields as null; treating
  null as a wrong type would halt startup over a harmless terminal record.
* **`schemas/` is for JSON Schema documents**: `TestAllWorkspaceSchemasParseAndValidate` requires `$schema` or
  `type` in every file there, so a data inventory stored under `schemas/` must be a self-describing schema document.
* **Allowlist parity needs one registry**: register MCP-projected operations from the package that owns them, so every
  binary and test that links it sees the same `ProjectionAllowlist()` that `.mcp.json` must equal.
* **Marker bijection needs counts**: a set of seen markers lets a copy-pasted duplicate pass; count per
  (id, surface). Only whole-line comment markers count, so prose that merely names the marker or the raw tool is never
  a producer.
* **Process**: PowerShell hashtables inside `foreach(@(@{...}))` lose their identity when splatted into `gh api`
  variables; iterate an ordered dictionary of plain strings. `create` refuses to overwrite a stale scratch file, so
  delete it first or the old PR body is silently reused.
