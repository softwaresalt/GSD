---
attempts:
    - artifact: docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 1
      p1_open: 10
      plan_revision: 1
      verdict: FAIL
latest_artifact: docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md
latest_attempt: 1
p0_open: 1
p1_open: 10
plan_id: wave3-session-lease-and-workflow-composites
plan_path: docs/plans/2026-11-25-wave3-session-lease-and-workflow-composites-plan.md
plan_revision: 1
verdict: FAIL
---

## Latest Review Summary

## Plan Review

* `dispatch_mode: multi-agent`
* `decision: FAIL`
* **Attempt**: `1` (reviewed `plan_revision: 1`)
* **Open Counts**: `P0: 1`, `P1: 10`, `P2: 8`, `P3: 5`
* **Plan Hardening Check (`P-006`)**: Required (`Requires plan hardening: yes`) and present, with `PA-W3-2` and `PA-W3-5` `approval_required` and the 3-threat model queued for `revision: 2` tightening.

### Persona Coverage (`Pass 1 — End-of-Stage Multi-Model Consensus`)

| Persona | Route / Mode | Recommendation | Summary |
|---|---|---|---|
| `Architecture Strategist` | Subagent (`anchor_review`: `gpt-6.2-sol`, `high`) | `FAIL` | Flagged `P1`s on workspace-wide lease admission locking, CLI lifecycle lease enforcement + keeping lease open until merge verified, unified branch-bound topology proof, merged-tree `ValidateClosureBundleBytes` across `DOC-01`/`checkpoint`, locked verify-after-each `SAFE_CLOSE` + recoverable `--reanchor-in-branch`, pre-spawn `supersedes_run_id` validation, diff-bound `task-finish`/`pre-pr` receipts, and producer-backed `Waza` single-count billing + epoch dedup. |
| `Security Lens Reviewer` | Subagent (`multi-agent`) | `FAIL` | Flagged `P1`s on `ops.ExecFixedArgv` allowlisting across `pre-pr`/`testgraph`/`SAFE_CLOSE`/`--reanchor-in-branch`, `origin/<defBranch>` + `merge-base` resolution in `topology.go`, exporting `ops.AcquireOSLockFileInRoot` + live-PID `--confirm-owner-dead` refusal + per-closure destructive authorization, and pre-`outputshape.Shape` `shipmentclose.Redact` scrubbing; `P2`s on `ValidateTaskID`, `CheckCompactContextThresholds` containment, `PA-W3-2`/`PA-W3-5` `approval_required`, and 3-threat model. |
| `Agent-Native Parity Reviewer` | Subagent (`multi-agent`) | `FAIL` | Flagged `P0` on unconditional mutating `CASCADE` inside `close-bundle` without per-closure destructive approval (`--allow-cascade --operator-reason`), and `P1`s on unifying capability health with `ops.PhaseCapabilityCache` (`.gsd/runtime/capability-health-cache.json`, zero unprobed `--set`), mandatory `--session-id`/`GSD_SESSION_ID` + audited `--skip-rubber-duck-check`, and adding `compact-context/SKILL.md(.tmpl)`, `gsd-dark-mode.prompt.md(.tmpl)`, and `P-001`/`P-010` to `U3.4a`; `P2`s on `format_output.go` budget and `EvidenceClass: "unavailable"` default on `session release`. |
| `Constitution Reviewer` | Subagent (`multi-agent`) | `PASS` | `0 P0`, `0 P1`; `P2` advisories on including `P-007`, `P-010`, `_ship` Role Boundary table, `Amendment Log 1.49.0`, and manifest-bound dual-stash (`74AF1E14` + `52C8BF78`) retirement in `U3.4a`; confirmed `10/10` `compound_refs` parity and `.mcp.json` foreign exclusion. |
| `Scope Boundary Auditor` | Subagent (`multi-agent`) | `PASS` | `0 P0`, `0 P1`, `0 P2`; confirmed 100% Wave 3 + `74AF1E14` + `52C8BF78` + Shaper/TOON coverage, zero Wave 4 leakage, and clean `ART-02` / `sizing.go` task granularity. |
| `Python Reviewer` (Go 1.24 rubric) | Subagent (`multi-agent`) | `FAIL` | Flagged `P1`s on untagged `lease.go` OS-lock compilation (resolved by exporting `ops.AcquireOSLockFileInRoot`), RE2 `\|` vs `|` in `go test -run`, `ClosureMode: "in_branch"` JSON `null` `merge_commit_sha` + disallowing `Detach: true`, and `context.Context` first parameter on blocking/I/O APIs; `P2`s on post-`Shape` `"Error"`-bypass truncation, `-cover`/CRLF `go test` timing regex, and integer nearest-rank math. |
| `Learnings Researcher` | Subagent (`Step 1.8` pre-review) | `PASS` | Verified all `10` `docs/compound/` precursors (`confidence: high`), mapped `1:1` into `compound_refs` and `Plan Hardening §1`. |

### Deduplicated Blocking `P0`/`P1` Remediation Queue (Required for `revision: 2` Delta Pass)

1. **`P0-1` (`U3.2b`, `U3.2e`, `U3.4a` — Per-Closure Destructive `CASCADE` Approval Gate in `close-bundle`)**: Require explicit audited `--allow-cascade --operator-reason <reason>` (logged to `.gsd/gates/close-bundle-audit.jsonl`) before `RunCloseBundle` executes mutating `RunCascadeClose`; without `--allow-cascade`, execute `P-015`-pure single-artifact `SAFE_CLOSE` (or halt at `pre_close` with `CASCADE_APPROVAL_REQUIRED` when `--require-cascade-approval` is set), preserving Principle VII and `P-017` dark-mode per-closure safeguards.
2. **`P1-1` (`U3.1a`, `U3.1b` — Export `ops.AcquireOSLockFileInRoot` & Single Workspace Admission Lock)**: Export `ops.AcquireOSLockFileInRoot` in `internal/ops` (`U3.1a`), serialize `Acquire`/`Resume`/`MarkInBranchClosed`/`Release` under one `.gsd/runtime/sessions/.admission.lease.lock` so cross-shipment checks and `shipment-brief.md` publication are race-free, complete interrupted `attempt == 1` brief emission on idempotent re-acquire without regenerating on `Resume`, and reject `--confirm-owner-dead` when same-host `IsProcessAlive` is true.
3. **`P1-2` (`U3.1b`, `U3.3b` — Single Canonical Capability-Health Store via `ops.PhaseCapabilityCache`)**: Project `CAPABILITY_HEALTH:` headers from `ops.DefaultCapabilityHealthCacheRelPath` (`.gsd/runtime/capability-health-cache.json`) using bounded live `.bin/{engram,kbdb}` probes via `ops.PhaseCapabilityCache.ProbeOrReuseCapabilitySurface`, removing competing `.gsd/runtime/capability-health.json` and unprobed `--set` flags (`P-014` Tier A item 4).
4. **`P1-3` (`U3.1b`, `U3.2c`, `U3.2e`, `U3.4a` — Mandatory `--session-id` Lifecycle Enforcement & Lease Active Until Merge)**: Require `--session-id` (or `GSD_SESSION_ID`) verified via `session.Verify` prior to mutation across `task-finish`, `rubber-duck-receipt`, `pre-pr`, `close-bundle`, and CLI `pipeline-topology --phase lifecycle` when `enforce_session_per_shipment` is `true`, and keep `in_branch` leases `active` (`phase: "in_branch_closed"`) until `gh pr merge` succeeds before running final `gsd session release`.
5. **`P1-4` (`U3.2a`, `U3.2b` — Unified Branch-Bound Anti-Spoofing Proof in `topology.go`)**: Verify `refs/remotes/origin/<defBranch>^{commit}` and `mergeBase := git merge-base HEAD <targetRef>` resolve, prove `<relBacklog>/archive/{shipment_id}.md` is absent from resolved trees at both `<targetRef>` and `<mergeBase>`, prove `<relBacklog>/queue/{shipment_id}.md` existed in `<mergeBase>..HEAD`, require `{shipment_id}-{feature_id}-closure.md` (`isInBranch == true` only) bound via `ValidateClosureBundleBytes`, and thread `prModeOverride` uniformly.
6. **`P1-5` (`U3.2a`, `U3.2d` — Pure Byte-Driven `ValidateClosureBundleBytes` Across `closure-evidence`, `DOC-01` & Merged-Tree `checkpoint/finalize.go`)**: Validate nested `post_close.postcondition_verdict == "pass"`, `-post-merge-closure.md` before `-closure.md`, and `in_branch` `last_code_affecting_head` ancestry + `merge_commit_sha == nil` over pinned `origin/<baseRef>` blobs in `VerifyCheckpointTerminalCondition`.
7. **`P1-6` (`U3.2b` — Pair-Locked Journaled `P-015` Verify-After-Each `SAFE_CLOSE` & Atomic `O_EXCL` `--reanchor-in-branch`)**: Hold `AcquirePairLock` across `SAFE_CLOSE` and `--reanchor-in-branch`, verify parent-feature and out-of-manifest survival/byte-invariance after **each** single-artifact operation under a durable journal, keep `INV-12` separate and approval-gated, and write `.superseded-<oldRunID>.json` with `O_CREATE|O_EXCL` before atomic `close-evidence.json` replacement on verified current `HEAD`.
8. **`P1-7` (`U3.2b` — Pre-Spawn Locked `supersedes_run_id` Validation & `in_branch` JSON `null` `merge_commit_sha`)**: Validate `supersedes_run_id` via `readVerifiedEvidenceRecord` before any subprocess spawn or rollback rewrite (`ExitLocked` on malformed values), emit JSON `null` for `merge_commit_sha` in `in_branch` mode, and reject `Detach: true` when `ClosureMode == "in_branch"`.
9. **`P1-8` (`U3.2c`, `U3.2e`, `U3.3a` — `ops.ExecFixedArgv` Allowlists, Pre-`Shape` `Redact`, Post-`Shape` Cap & Diff-Bound Receipts)**: Run all test/backlogit/git subprocesses through `ops.ExecFixedArgv` (`16 MiB` bounded buffers), scrub via `shipmentclose.Redact` + `strings.ToValidUTF8` before `outputshape.Shape` with a post-`Shape` cap when `Bypassed && !ExactRead`, validate `--task` via anchored regex + `os.OpenRoot`, bind `task-finish` and `rubber-duck` receipts to `(shipment_id, task_id, head_sha, diff_tree_sha)` with `docsonlycheck`-derived `--docs-only` and audited `--skip-rubber-duck-check`.
10. **`P1-9` & `P1-10` (`U3.1a`..`U3.4b` — Producer-Backed `Waza` Billing + Epoch Dedup, `format_output.go` CLI Split, `context.Context` First Params, RE2 `-run` Alternation & Full `23`-File Policy/Skill/Prompt Batch)**: Add `session_id`/`attempt` attribution + `gsd session record-usage` + `EpochID` deduplication + `EvidenceClass: "unavailable"` default on un-counted `release` + integer nearest-rank math, budget `internal/cli/format_output.go` cleanly in `U3.2c`, thread `ctx context.Context` across all blocking/I/O Go functions, fix `\|` -> `|` in `go test -run`, and expand `U3.4a` to `23` files (adding `compact-context/SKILL.md(.tmpl)`, `gsd-dark-mode.prompt.md(.tmpl)`, `P-001`/`P-007`/`P-010`/`Amendment Log 1.49.0`, and multi-item `source_stash_id` retirement).
