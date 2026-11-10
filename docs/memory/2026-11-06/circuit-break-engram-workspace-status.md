---
type: circuit-breaker
timestamp: "2026-11-06T19:41:28Z"
agent: "Ship"
skill: "direct checkpoint recovery"
breaker_type: universal
operation: "engram workspace-status"
attempts: 3
identity: "workspace-status C:\\Source\\GitHub\\GSD daemon Ready failure"
---

# Circuit Breaker - Engram Workspace Status

The shared same-operation circuit is **tripped**. Do not retry workspace
status or route the same readiness operation through another transport,
process, model, phase, or worktree. No repair has been verified.

## Failure Chain

All three attempts target workspace `C:\Source\GitHub\GSD`. The stable
observable error is: `daemon unavailable: Daemon failed to reach Ready
state within 30000ms.` The `--timeout` option did not change that
observable readiness failure.

### Attempt 1 — Stage, tool reference 1426

- Time: chained shell started `2026-11-06T18:32:36Z`; the subsequent
  `map-code` command was stopped approximately `2026-11-06T18:33:40Z`,
  as reported by Stage. The workspace-status failure occurred before
  that stop; its exact completion time was not captured.
- Exit/timeout: nonzero CLI result after the 30,000 ms Ready limit;
  exact native exit not captured. The later terminated `map-code`
  command is a separate operation and is not one of these three attempts.
- Normalized command: `.\.bin\engram.exe --workspace . workspace-status`.
- Phase: Stage readiness; affected path: workspace root above.
- Diagnostic artifact: none supplied; raw capture omitted.

### Attempt 2 — Ship, tool reference 1456

- Time: after `2026-11-06T19:32:57Z` and before
  `2026-11-06T19:36:49Z`; exact start and stop times not captured.
- Exit/timeout: `TIMEOUT_TERMINATED`; native Engram exit not captured.
  The command remained running after the initial 30-second wait and two
  25-second reads; its command process tree was stopped.
- Normalized command:
  `.\.bin\engram.exe --workspace C:\Source\GitHub\GSD --timeout 12 workspace-status`.
  The original invocation piped output to a JSON-summary process.
- Phase: selected Ship checkpoint recovery readiness; affected path:
  workspace root above.
- Diagnostic artifact: none; raw capture omitted.

### Attempt 3 — Ship, tool reference 1458

- Time: before `2026-11-06T19:36:49Z`; exact start time not captured.
- Exit/timeout: native Engram exit `2`; the error itself reports the
  30,000 ms Ready limit.
- Normalized command:
  `.\.bin\engram.exe --workspace C:\Source\GitHub\GSD --timeout 12 workspace-status`.
- Phase: one permitted readiness retry before the shared circuit was
  known to be tripped; affected path: workspace root above.
- Diagnostic artifact: none; raw capture omitted.

## Context and Handoff

- Attempts were linked by the same workspace, operation, and Ready error;
  Stage's earlier failure was supplied after Ship's two attempts. Cosmetic
  argument and phase differences do not reset or recount the chain.
- Engram had previously been bound and `ENGRAM_OK` in this live Ship
  context. Its subsequent unavailability does not authorize degraded
  checkpoint restoration or a bound-state guard bypass.
- Parent read-only process observations identify an existing workspace
  daemon PID `4456`, created at `2026-11-06T19:35:03Z`; at
  `19:37:41Z` it showed 169.625 seconds CPU and 254.5 MiB, and at
  `19:39:49Z` 304.734 seconds CPU and 254.8 MiB. Attribution to an
  individual attempt and any cold-start or busy-loop diagnosis are
  unproven. No listener address was captured. No shared daemon or shim
  was terminated by that parent inspection.
- The 51-record checkpoint inventory had no reported anomalies.
  `checkpoint-20261106-172015.json` remains active, un-restored, and
  unresolved. This memory file is not a checkpoint restore source.
- Stage's reviewed plan revision 19, formal attempt 14 `PASS`, and
  15-path correction handoff are recorded at
  `.proof-scratch/pr73-stage19-final-handoff.json`; the parent reports the
  preservation guard verified. These are execution context, not permission
  to resume while the bound state is unavailable.
- PR [#73](https://github.com/softwaresalt/GSD/pull/73) remains at
  `76a4ec65019b460c0e78f5d41340372879380f62`. No correction commit,
  push, review reply, or thread resolution was performed.
- Logging controls: no raw capture was taken; the applicable limits are
  1 MiB or 10,000 lines, whichever occurs first, bounded by the command
  timeout. No credentials or raw environment values are retained.
- Resolution: `ESCALATION_DEGRADED` for the unavailable Engram handoff;
  this is an informational operator handoff only. No extra model, daemon,
  or tool attempt is authorized by it. Await operator guidance.
