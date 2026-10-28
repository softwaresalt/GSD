---
title: "Safe-path primitives: resolve components in order, default and saturate bounds, validate UTF-8 before decoding"
source: docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md
doc_type: learning
---

# Safe-path primitives: resolve components in order, default and saturate bounds, validate UTF-8 before decoding

**Date**: 2026-10-28
**Context**: Shipment `185-S` / feature `179-F` (`internal/ops` primitives), Copilot and local review findings.

## Lessons

* **Containment**: `filepath.Clean` before `EvalSymlinks` collapses `link/../x` into `root/x` while the OS opens
  `<link target>/../x`. Walk the candidate one component at a time, resolve each existing component, and apply `..`
  to the resolved path. Then compare to the resolved root.
* **Bounded readers**: a zero or negative bound must fall back to a default, never mean unbounded or one byte.
  `limit+1` lookahead overflows at `math.MaxInt64`, so saturate it.
* **UTF-8**: `encoding/json` replaces invalid UTF-8 with U+FFFD, which can collapse distinct keys. Check `utf8.Valid`
  first and quarantine with the raw bytes retained.
* **Exec**: a shell denylist must cover `ash`, `csh`, `tcsh`, `busybox` and batch scripts (`.bat`, `.cmd`), and is
  defence in depth behind the allowlist, not a substitute for it.
* **Process**: the Copilot review under `--enforcement required` arrives several minutes after PR creation; poll,
  do not re-request.
