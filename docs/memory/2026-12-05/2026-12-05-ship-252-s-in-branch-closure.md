---
title: "Ship continuity: 252-S in-branch closure"
date: "2026-12-05"
agent: "ship"
shipment_id: "252-S"
session_id: "ship-252-s-dark-1-r5"
status: "closure_evidence_recorded"
observed_revision: "ad45887d13520ca17e799ff964fa43b62e0005bf"
schema_version: "1.0.0"
---

# Ship continuity: 252-S

Session `ship-252-s-dark-1-r5` continued shipment `252-S` after its receipt
baseline had been invalidated by a repo-wide lint remediation commit. The
out-of-scope files were restored byte-for-byte through forward commits, the two
U8 lint findings and one Windows lint finding were fixed in isolated commits,
and the U8 task and rubber-duck receipts were refreshed.

Phase 1 CI exposed a real POSIX CAS regression: the pre-rename guard ran after
the temporary rollback hard link was created, so single-link verification
rejected ordinary writes. The CAS fix moved the guard before rollback-link
creation, validated the transient twin link, and restored timestamps with
nanosecond precision. All affected package tests passed under the CI Go 1.24
Linux toolchain.

The first in-branch SAFE_CLOSE archived the members but stopped at an obsolete
generic shipment move. The closure completed through backlogit's governed
`shipment ship` operation under P-017 cascade pre-authorization. The temporary
unapproved SAFE_CLOSE-to-cascade code route was then reverted; the closure
evidence was reanchored to
`ad45887d13520ca17e799ff964fa43b62e0005bf` after the Copilot review fixes.
The next round of hosted review prompted rooted schema-directory publication
and inode-bound timestamp restoration across POSIX and Windows; focused Linux,
Windows, task-receipt, and pre-PR verification all passed.

Closure outcome: `READY_WITH_CONDITIONS`. The authoritative operational record
is `docs/closure/252-S-245-F-closure.md`; Draft PR `#125` remains the mutable
current-head readiness surface.
