---
title: "Portable PowerShell containment checks, CI-safe count assertions, and legacy variable seeding"
date: 2026-10-28
problem_type: process
category: scripting-portability
tags: [powershell, linux-ci, convert-to-kbdb, manifest-variables, tests]
---

# Portable PowerShell containment checks, CI-safe count assertions, and legacy variable seeding

Three lessons from the 213-F kbdb migration (PR #32 CI and review fixes).

## PowerShell path splitting on Linux

* `String.Split(string[], ...)` in PowerShell 7 on Linux did not split on `/`, so a
  containment check that walked path segments silently skipped every segment and passed.
  Use the regex operator, which handles both separators: `$path -split '[\\/]'`.
* A backslash-relative path passed to `Join-Path` on Linux is a literal filename containing
  backslashes, not a nested path. Build paths from separate segments (`Join-Path $a 'b'`)
  rather than embedding `\`.
* Fixed in `76f8d08` for `scripts/convert-to-kbdb.ps1`. A guard that cannot fail on the
  CI platform needs a negative test there, not only on Windows.

## Count assertions must not depend on untracked queue files

* CI checks out tracked files only. A test asserting backlog item counts that read local
  untracked queue files passed locally and failed in CI. Assert against queue plus archive
  (tracked state), never on files that exist only in a developer's working tree (`de23481`).

## Legacy manifest variables must seed renamed variables

* When a variable is renamed (`GRAPHTOR_*` to `KBDB_*`), existing harness manifests still
  carry only the legacy keys. Seed each new `KBDB_*` variable from its legacy
  `GRAPHTOR_*` value before applying defaults, otherwise upgraded workspaces silently
  lose customized values (`9fd9646`). Likewise prefer the renamed binary path and keep
  probing the legacy one.
