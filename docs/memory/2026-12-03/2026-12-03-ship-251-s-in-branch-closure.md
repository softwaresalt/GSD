---
title: "Ship continuity: 251-S in-branch closure"
date: "2026-12-03"
agent: "ship"
shipment_id: "251-S"
session_id: "ship-251-s-dark-26"
status: "closure_evidence_recorded"
observed_revision: "c93e15d69dd1c05f9259a339ea99cfc2fae1f862"
schema_version: "1.0.0"
---

# Ship continuity: 251-S

The configured Ship route resumed checkpoint
`checkpoint-20261203-050657.json` as session `ship-251-s-dark-26`. The
end-of-ship review completed with 10/10 caller-owned ACK preflights and
`READY_WITH_FOLLOWUPS` at `P0=0`, `P1=0`.

Hosted Phase 1 CI found two in-scope fixture/documentation gaps. The Linux
backlogit probe fixture now initializes a Git repository, and the startup
guidance now tells operators to restore the provided runtime bundle instead of
invoking a removed installer. Both fixes passed targeted tests, full build,
receipt refresh, post-fix delta checks, and current-head Copilot review.

The in-branch close initially selected SAFE_CLOSE, archived the members, and
stopped on backlogit's rejected generic shipment move. The governed
`backlogit shipment ship 251-S` operation completed the partial close at
`c93e15d69dd1c05f9259a339ea99cfc2fae1f862`. The failed evidence remains as a
superseded record; the authoritative closure evidence records the successful
postcondition.

Closure outcome: `READY_WITH_CONDITIONS`. The authoritative evidence pointer is
`docs/closure/251-S-244-F-closure.md`; Draft PR `#124` remains the mutable
current-HEAD readiness surface.

