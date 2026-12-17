---
description: "Circuit breaker protocol — prevents agents from entering infinite retry loops on persistent failures"
applyTo: '**'
---

# Circuit Breaker Instructions

## Universal Retry Threshold

**MAXIMUM_RETRY_THRESHOLD = 3.**

The threshold is exactly three counted failures for the same operation.

Count every non-zero native exit, tool or validation failure, and timeout as
soon as observed. The only exemption is progress exit 9 from `gsd shipment
cascade-close --detach` or `--poll` within the supervision budget below.

After three failures of the same operation with substantially the same error,
stop immediately. Do not split, disguise, or rerun the operation, including
as a diagnostic. Cosmetic argument changes, another tool transport, shell,
worktree, model, parallel work item, pause, or context compaction never reset
the counter. Do not ignore or mask a failing exit status.

### Same-Operation Identity and Hidden Details

Identify the operation by normalized command or tool, target, working
directory, workflow phase, and allowlisted non-secret environment keys with
redacted or one-way-digested non-secret values. Never fingerprint or persist
the full environment, secret-bearing values, or raw command payloads.

When details are hidden, count failures against that provisional identity.
When details are available, link each counted attempt to its native exit or
timeout, stable target/code, normalized message, affected path, phase, and
diagnostic evidence. Do not recount or reset when linking identities.
Hidden or truncated output does not prove a different error. After the third
failure, inspect existing evidence only; do not generate it by rerunning.

### Counted Diagnostic Transport

After one or two failures, change transport only if output limits hide details
and only as the next numbered attempt. Count its failure immediately. Preserve
the native exit status separately from captured output; exit zero closes the
chain only if it verifies the same operation succeeded. Return to normal
logging immediately after diagnosis or success.

### Skill-Managed Loop Exception

The build-feature and fix-ci loop limits (5 each) apply only within those
skills and only for genuinely different observable errors backed by distinct
evidence. The third same-operation failure still trips the universal breaker.

## Escalation Protocol

Upon hitting the retry threshold (universal or skill-managed):

1. **Stop** — do not attempt the operation again, do not schedule a post-trip
   probe, and do not route the same operation through a parallel counter.
2. **Log** — record the failure chain as a session memory checkpoint at
   `docs/memory/{YYYY-MM-DD}/circuit-break-{operation-slug}.md`.
   All workspace logs MUST be bounded and follow these controls:
   * Canonicalize the workspace root and candidate diagnostics path before any
     raw capture.
   * Write workspace diagnostics only below an ignored `logs/diagnostics/` path
     after verifying the ignore rule and confirming the canonicalized
     diagnostics path stays inside the canonicalized workspace root.
   * If canonicalization fails, or the resolved diagnostics path escapes the
     workspace root (including through a symlink/junction/reparse point),
     omit the raw capture and retain only the bounded, redacted checkpoint
     evidence below. Never write captures outside the workspace.
   * Capture combined stdout and stderr only up to 1 MiB or 10,000 lines,
     whichever is reached first, and never beyond the command timeout. Preserve
     the native exit status separately.
   * Inspect at most the final 64 KiB or 500 lines, or a smaller identified
     failure block.
   * Persist only a redacted summary and evidence link; exclude secrets,
     credentials, tokens, sensitive output, raw payload content, and raw
     environment values.
   * Apply bounded extraction retention: retain the ignored raw capture only for
     the active diagnostic session, then use the repository-approved log
     disposition path. A memory checkpoint retains only the redacted excerpt,
     hash, and limits used.
   Each entry MUST include:
   * Timestamp (ISO 8601)
   * Operation that failed
   * Attempt count
   * For each attempt: native process exit code or timeout marker, normalized
     command/tool target, cwd, workflow phase, stable target/code, normalized
     message, affected path, and diagnostic-evidence link
   * Whether an identity was provisional and how it was linked to concrete
     evidence without recounting prior attempts
   * Files involved
   * Agent and skill context
   * Whether this was a universal or skill-managed breaker trip
3. **Prompt** — surface the following message to the operator:
   `Circuit breaker triggered after {N} consecutive failures. Details: docs/memory/{filename}. Please advise.`
4. **Checkpoint** — write a memory checkpoint so session state is preserved if
   the operator decides to restart or reassign.
5. **De-escalate diagnostics** — After diagnosis or success, diagnostic
   verbosity MUST return to normal logging with immediate de-escalation. Do not
   keep high-volume capture, expanded tracing, or diagnostic transports enabled
   beyond the bounded diagnosis window.

## Domain-Specific Limits

These limits supplement the universal threshold. The most specific applicable
limit governs, but same-operation attempt three still trips the universal
breaker.

| Counter                                     | Limit | Action on breach                                    |
|---------------------------------------------|-------|-----------------------------------------------------|
| Build/test fix attempts per task            | 5     | Mark task `blocked`, exit loop (skill-managed) |
| Same-error recurrence within skill loop     | 3     | Universal breaker applies on attempt 3: stop, log, prompt |
| Consecutive same-check failures in fix-ci   | 3     | Halt fix-ci, report check stability issue           |
| Total fix-ci cycles per PR                  | 5     | Halt, leave PR open for manual intervention (skill-managed) |
| Consecutive task failures                   | 3     | Halt session, prompt operator for guidance          |
| Review-fix cycles per task                  | 2     | Halt unresolved C1-in-scope findings for remediation handoff; only qualifying out-of-scope P0/P1 defects follow P-021 C2 |
| Tasks attempted in session                  | 20    | Halt, write memory checkpoint, exit session         |
| Session stalls                              | 3     | Halt, write checkpoint, prompt operator             |

## Cooldown Delay (No Auto-Reset)

After one or two likely transient failures on a non-critical operation, delay
the next counted attempt by up to 5 minutes if preferable to
immediate escalation. Never use cooldown for mandatory gates, logic or
contract failures, or repeated trips that rule out a transient cause. Cooldown
does not change identity, reclassify failures, or permit a post-trip probe.

### Review-Fix Cycle Definition

A review-fix cycle is one complete iteration of: (1) invoke review skill →
(2) parse findings → (3) apply fixes. Cycle counting starts at 0 (first review).
After `MaxReviewFixCycles = 2`: only a genuine P0/P1 product/correctness
defect that FAILS the P-021 C1 same-contract-surface test (below) qualifies
for P-021 C2 `DEFERRED SCOPE EXPANSION` stash capture before the task is
committed and moved to `done`. Out-of-scope P2/P3/advisory
observations stay in PR review notes with zero stash writes. A finding that PASSES C1 and
remains unresolved SOLELY because this 2-cycle budget is exhausted is
different: per the Symmetric guard below, it is never captured as a deferred
scope expansion (it was never out of scope) and it MUST NOT be silently closed
as a backlog item either — halt the task instead and escalate that in-scope
finding to the operator for explicit disposition (extend the cycle-count
limit, or explicitly accept documented residual risk).

### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)

`MaxReviewFixCycles = 2`: Cycle-2 halt before Fix 3; unresolved in-scope P0/P1; controller-owned P-013.6 grounding/checkpoint/canonical grant: `gsd-interview-me (mode: remediation; handoff: inline)`; P-010 strictly read-only. P-017 `DARK_MODE_HALTED`/no auto-assume. P-021 C4: `FIX_IN_SCOPE`/`DEFER_C2`/`ACCEPT_RESIDUAL`/`GRANT_EXTENSION`; +1/+2 never expands `owned_paths`. `MAXIMUM_RETRY_THRESHOLD = 3`; `build-feature = 5`; `fix-ci = 5`; `Post-Fix Delta Check` non-consuming.

**Scope bound (P-021 C1)**: the 2-cycle count above bounds HOW MANY cycles are
permitted; it does not by itself bound WHAT may be fixed within a cycle. Every
finding raised during a review-fix cycle MUST also pass the P-021 C1
same-contract-surface test before it is fixed: a finding is in scope ONLY if
fixing it requires ONLY completing the exact change already authorized — the
same contract surface. `same file`, `same function`, `same PR`, `same
subsystem`, and `related` are NOT sufficient to put a finding in scope on
their own. Genuine ambiguity resolves OUT of scope — this is the fail-safe
default, not an exception to it.

Three worked discrimination cases (provenance:
`docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md`):

* A finding that the shared-instruction verifier is missing the new field →
  **same surface** (the field itself) → fix it.
* A finding that a regex does not handle an object-separated form → **different
  surface** (matcher robustness, not the new field) → defer, even though it is
  in the exact same function, file, and PR, and was itself in scope for an
  earlier authorized cycle.
* A finding that a policy interaction is unresolved → **different surface and a
  different kind of work** (design/decision work, not a mechanical fix) →
  defer.

**Capture requirement (P-021 C2)**: only a genuine out-of-scope P0/P1
product/correctness defect within the workspace threat model MUST be captured
as a `DEFERRED SCOPE EXPANSION` stash entry before closure. This is independent
of whether a PR or thread exists. P2/P3/advisory and theoretical hardening
observations remain in PR review notes only; do not write them to the stash.

**Symmetric guard (P-021 C3)**: a same-contract-surface completion of the
authorized change IS in scope and MUST be fixed, not deferred. A qualifying
C2 defect without capture and a residual-risk record violates P-021 C7.

**Cycle-limit disposition (P-021 C3, hardening H14)**: this is exactly the
cycle-limit disposition described in the Review-Fix Cycle Definition above —
the capture-as-backlog-item action attaches only to qualifying C1-failing P0/P1 defects, never
to an unresolved in-scope one, which halts and escalates to the operator
instead.

These scope rules narrow WHAT is fixed inside a cycle; they do not relax, widen,
or otherwise alter the `MaxReviewFixCycles = 2` semantics above.

## Stall Detection

Commands that exceed their timeout are counted as failures:

| Command type                                         | Timeout                                                                                                                                            |
|------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------|
| Build/test                                           | 45 minutes                                                                                                                                         |
| `gsd shipment cascade-close`, `gsd shipment close-bundle`, or `gsd ship close` (mutating close) | its supervision budget: the command's own `--timeout` (30-3600 s; sized per the shipment-reconcile Timeout sizing note) + 600 s supervision margin |
| Other commands                                       | 5 minutes                                                                                                                                          |

If a command exceeds its timeout, terminate the process and count it as one
failed attempt toward the retry threshold immediately. The timeout marker is
part of the same-operation evidence, just like a native process exit code.

The mutating shipment close row is the one exception to
terminating at the command's timeout. Its `--timeout` bounds only the
`backlogit shipment ship` child, and the command's runner alone owns that
child's expiry: it kills the child's process group and records the timeout
itself. The engine probes, preflight, and revalidation run before that timer
starts, and child cleanup, postcondition checks, evidence persistence, and
lock release run after it, so the wrapper is supervised by its supervision
budget, `--timeout` + 600 s, instead. The 600 s supervision margin covers two
30 s engine probes, the bounded kill and reader-join cleanup of each spawned
process (at most 70 s each), and headroom for the untimed workspace reads and
writes. The agent MUST NOT terminate the wrapper before the supervision budget
elapses: a wrapper killed early can leave `backlogit` running unsupervised, the
evidence record at `invoking`, and the pair lock in place. Only a wrapper still
running after the full supervision budget is terminated, counted as a failed
attempt and a session stall, and escalated to the operator, because its
evidence record and pair lock need operator review.

For a `--detach` run, the supervision budget bounds the whole `--poll` sequence
that starts at the `--detach` exit 9, not each `--poll` call: `--poll` is a
short, read-only, idempotent read, and exit 9 from it means the supervised run
is still going within its budget, not a stall and not a counted failure (see the
Universal Retry Threshold exemption). A `--poll` that reports exit 7
with `recovery_available`, or a run still reporting exit 9 after the full
supervision budget, is escalated to the operator (the latter counted as a
failed attempt and a session stall); the agent never kills the supervisor or
deletes the pair lock, and routes the orphaned run to `--recover --dry-run`.

### Session Stall Counting

A **session stall** occurs when the agent encounters a blocking condition that
prevents forward progress. The session stall counter increments when:

1. A command exceeds its timeout (build/test: 45 min; mutating
   shipment close wrappers: their supervision budget, `--timeout` +
   600 s; other: 5 min)
2. A file lock acquisition blocks and the retry also fails (per concurrency protocol)
3. A required tool or MCP surface becomes unavailable mid-session

After 3 session stalls in a single session, the agent MUST halt execution,
write a session checkpoint to `docs/memory/`, and prompt the operator:

`Session stall limit (3) reached. Environment may be unstable. Please investigate.`

Each stall MUST be logged in the circuit breaker checkpoint with the stall type,
timestamp, and the action that was blocked. Stall diagnostics follow the same
workspace-log bounds, redaction, raw-payload exclusion, bounded extraction
retention, and immediate de-escalation rules as other breaker diagnostics.

## Log Format

Each circuit breaker checkpoint in `docs/memory/` follows this structure.
Keep captured output within the explicit limits above and redacted; include
summaries or links to ignored bounded artifacts rather than full raw output.

**YAML-safe scalar encoding (REQUIRED).** Emit `agent`, `skill`, `operation`,
and `identity` using a JSON string encoder, never as bare or naively quoted
values. When changing the format, verify YAML parse and exact round-trip for
double quotes, embedded and trailing backslashes, colon-space, and space-hash.
See `docs/references/circuit-breaker-checkpoint-encoding.md` in the GSD source
repository for regression examples.

```markdown
---
type: circuit-breaker
timestamp: {ISO 8601}
agent: {JSON string literal, e.g. "Ship"}
skill: {JSON string literal, e.g. "direct" or "read \"config\" file"}
breaker_type: {universal | skill-managed | session-stall}
operation: {JSON string literal, e.g. "uv build"}
attempts: {count}
identity: {JSON string literal, e.g. "provisional-fingerprint-1"}
---

# Circuit Breaker - {operation}

## Failure Chain

### Attempt {number; repeat for each counted attempt}
- Exit/timeout: {native process exit code or timeout marker}
- Operation evidence: {command/tool target, cwd, phase, stable target/code, path}
- Normalized message: {bounded redacted summary}
- Diagnostic artifact: {bounded redacted link or "none"}

## Context
- Files involved: {list}
- Provisional-to-concrete identity link: {how attempts were linked without recounting}
- Logging controls: {byte limit, line limit, time limit, redaction, retention}
- Resolution: Circuit breaker triggered. Awaiting operator guidance.
- Suggested next steps: {if any}
```
