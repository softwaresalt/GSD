---
title: "257-S Shipment Documentation Consistency Audit"
schema_version: "1.0.0"
shipment_id: "257-S"
outcome: "AUDIT_FOLLOWUPS"
observed_revision: "1c837a5237f4a264b028745623fab4c5396e9c25"
last_code_affecting_head: "1c837a5237f4a264b028745623fab4c5396e9c25"
---

# 257-S Shipment Documentation Consistency Audit

The audit covered the shipment-created or touched documentation, backlog,
instruction, agent, skill, template, manifest, plan, review, and memory
surfaces visible at observed revision
`1c837a5237f4a264b028745623fab4c5396e9c25`. Its immutable code subject is
the same revision.

## Outcome

`AUDIT_FOLLOWUPS`

The audit found stale queue-path references and over-broad statements about
runtime-only receipts in the prior form of this record. Those path references
and claims are corrected here. The outcome records the corrected evidence
semantics and the separately captured out-of-scope follow-ups; the mutable PR
body remains authoritative for the current-HEAD readiness claim.

## Delta Re-Audit

The post-review stash delta was checked at observed revision
`3997f2e37b22b74e5a7254426692ded47f6a7627`. Entries `DB5C9415` and
`08CA8DFC` are active P-021 deferred-scope captures with distinct C1
boundaries. Unrelated operator entry `3DF4EB99` remains active and unmodified.

The pre-review documentation delta from observed revision
`796882edb8b0546f9bcd1fda94f486ed7c811d21` corrected the plan-review H1
structure and removed its duplicate summary heading; all referenced IDs,
statuses, verdicts, and archive paths remain consistent. The final line-ending
delta restored the required EOF newline on `.backlogit/queue/250-F.md` without
changing feature identity, status, scope, or linked artifacts.

The converged lint delta at
`87a8304856db5b142545ccc66d6d9e0b0367d868` removed three stale private
helpers and made the receipt-kind test's tagged switch explicit. The scoped
lint result is zero issues, and refreshed `250.005-T` / `250.006-T` task and
rubber-duck receipts bind that same code head and owned-path digest.
The Linux pre-PR runner then exposed a test-fixture mismatch under Go 1.27:
the POSIX runner installs `exec.Cmd.Cancel`, which requires a
`CommandContext`-created command. The C1 test correction at the new code head
constructs that fixture with `exec.CommandContext`; the `250.003-T` task and
rubber-duck receipts were refreshed accordingly. The bounded flat-leaf review
then tightened the same test to require an unwrapped `*exec.ExitError`, and a
second receipt refresh binds that verification.

The Windows timing remediation at
`ca57fe75c350baebf9e6e14d7509f11493e8a9cb` changed the `workflow pre-pr`
default timeout from 20 minutes to 45 minutes and the Windows package
parallelism default from `-p 2` to `-p 4` under the explicit operator
authorization governing this resumed 257-S work. The Stage-owned task, plan,
review, and deliberation still contain their earlier values; Ship did not
rewrite those planning artifacts, and the named stale-data handback is
`2CF12DFA`. The focused timeout and host-parallelism regressions passed, and
`golangci-lint run --new-from-rev main` reported zero issues. The unfiltered
Windows `internal/cli` run and selective package run exposed the unrelated
pre-existing `TestGatePipelineTopologyForceNeverOverridesUnusableHoldScan`
failure; that path is outside `250.005-T`'s C1 file budget and is captured as
`C5CB9BDC`. The repository-wide Linux lint result remains captured by
`B4E68BE2`. The later stash delta is visible in reviewed candidate
`70285d93e34d35816dbe2df5697240ca337c9d6a`, where `B4E68BE2`, `C5CB9BDC`, and
the existing `DB5C9415` / `08CA8DFC` entries remain separately bounded.

The operator-authorized `250.014-T` amendment is recorded at code head
`f7433818a22f9f431292ebdbd4a1534756c6b37b`. The scoped implementation routes
sealed review-packet directory preserve, install, rollback, and quarantine
renames through bounded retry handling for transient Windows `errno 5` and
`errno 32` failures while returning non-transient errors immediately. The
deterministic RED receipt passed its cadence validator, the targeted
`TestPrepareReviewPacket` suite passed, `go test ./internal/ops/...` passed,
and `golangci-lint run --new-from-rev main` reported zero issues. The task and
rubber-duck receipts bind the owned-path digest
`10df0242bbc5bc6526f5854752429de2b1d5a1bd07d39106f17cab22331c8c02`.

The bounded flat-leaf delta review from
`8388ec09de0480ef915f1696eb3ccfde0e6e55dc` to
`98a331a4ecd63e0057ab26449730f25373d54931` included the
`6f767d483a7c3158dbd606139ce3633acfb8dbf7` operator-authorized plan and
shipment amendment. The re-audit accounted explicitly for active stashes
`0C2861E9`, `83BAC60E`, and `6494974F`; `6494974F` remains active for the
unrelated KBDB and Git flakes after the `250.014-T` Windows rename issue was
fixed. The review's in-scope retry-classification finding was corrected at
immutable code head `f4256cf86d8bfb781f58a71e90fed3bfc8e0f90f`: retries are
now limited to concrete Windows transient errnos, while tests cover immediate
failure for non-transient errors, retry-budget exhaustion, and byte-identical
restoration after rollback and quarantine. The local Stage-owned planning-data
handoff is `26EB39DD`; the broader rename-ancestor containment and
quarantine-exhaustion hardening observations are `9EB8E72E` and `265D9604`.
These captures are follow-ups, not evidence that the canonical `workflow
pre-pr` gate has passed.

The subsequent bounded review-fix delta at
`7b1fa1e440b6e8b69cbd9bbf894875ac3775a0fb` enabled concrete Windows
classification in the permission fail-fast test; the accompanying
documentation delta clarified the historical receipt anchor. Code head
`235c433fca324ac332a9a7a9dd477aa03d29603e`
then narrowed the packet-specific retry predicate to Windows `errno 5` and
`errno 32` exactly and exercised a transient failure on the restore performed
after quarantine. The full targeted review-packet harness and scoped lint
passed after both corrections.

The operator-authorized bounded diagnostic amendment at
`eebd602a5ce230109e4b43f54f997a4e20219a2f` retains the final 4096 bytes of
child `stderr` while draining the pipe to EOF and includes the trimmed capture
on initialize, tools/list, get_status, pipelined-read, and reap failures. The
focused mock test proves an early child EOF reports the exact diagnostic line.
The prescribed targeted CLI suite passed, and
`golangci-lint run --new-from-rev main` reported zero issues. Refreshed
`250.008-T` receipts bind the owned-path digest
`12876b6c7ae24687a827c9b0adccbf1add27d0a5477bf87538fa1af64c2d42e0`.

The operator-authorized `250.015-T` implementation at
`fce1cb7e69a3f0071091f8d3505b18b803a6adda` closes the Windows ancestor-swap
window in the installed and templated PowerShell launchers. Both paths now
pin the complete ancestor chain, create one child segment at a time with
`CreateDirectoryW`, inspect directory and non-reparse attributes directly on
each pinned handle, retain mutation guards through Copilot execution, and
dispose pins before reporting failures. The full containment contract passed
five consecutive runs, the scoped lint result is zero issues, and the
rubber-duck receipt records `P0=0 P1=0` for owned-path digest
`cb1178a7c1abc17e469c5f5de68b25ef36df001e12496d23ff720c4c0fed1be1`. The
pre-existing `.env.local` handle-hardening observation remains independently
captured as out-of-scope follow-up `D77D4B00`.

The operator-authorized `250.008-T` Option A1 amendment at
`3dc41563d9d7ed7ea37786f5d39f5976028ac896` retries only a zero-byte
`initialize` `io.EOF` after the child has already exited with empty `stderr`.
Each attempt is reaped before a bounded 250 ms or 500 ms backoff; protocol,
timeout, non-empty-stderr, and active-process failures remain fail-fast.
Focused mock coverage proves transient recovery, three-attempt exhaustion with
`exit=` / `stderr=` diagnostics, and immediate failure when `stderr` is
non-empty. The prescribed targeted CLI suite passed on its second run after
one unrelated real-KBDB `get_status` timeout; the scoped lint result is zero
issues. Refreshed `250.008-T` receipts bind the owned-path digest
`46fc8856704440b06d006d4e2ed48e63ab2c9215c0745e824ae725dc7d504e83`,
superseding the prior historical digest
`12876b6c7ae24687a827c9b0adccbf1add27d0a5477bf87538fa1af64c2d42e0`.

The bounded flat-leaf review of that amendment found and fixed an in-scope
classification flaw: a parent-initiated stdin close could induce an active
child's exit, and a nonzero child exit could mask incomplete orphan cleanup.
At `ffabb308369db7f77970e35933edfb0b66afa211`, natural child exit is observed
before any stdin shutdown, cleanup completion is tracked separately from the
child wait error, retry eligibility uses raw stdout/stderr byte counts, and
focused coverage proves the active-process path never retries. The reviewed
task receipt now binds owned-path digest
`62a3b4272357dd894a970368f9716a74152ad46eb06123120903c8c7241163ff`,
superseding the interim `46fc885670...` amendment digest.

The second bounded delta review identified one remaining process-tree gap:
an immediate parent exit could precede the one-time descendant sample. At
`3b50bba8a426dd72a40c3108eb8cb288c95ea9e5`, sampling begins when the child
session starts and continues until `Wait` completes; cleanup joins that
sampler before classifying the process tree, so retries cannot overlap a
previous attempt's live descendant. The task receipt at that stage binds owned-path
digest `f4f0f783c82f196cfe214d7191c071fa9e4f88468906abdd611a5085b951ce07`,
superseding `62a3b427235...`.

The explicit operator P-021 C4 `GRANT_EXTENSION (+1)` received in the
active Ship session on 2026-12-14 is bounded to
`internal/cli/kbdb_direct_mcp_test.go` without any owned-path expansion; this
session-local disposition is not represented in the Stage-owned task artifact.
At
`f147f3260e9e12283ffe3f34b0f5358c6875d595`, the pipelined `initialize` read
now uses the same zero-byte `io.EOF`, empty-stderr, child-reaped retry
classification as the non-pipelined read, preserving `exit=` and `stderr=`
diagnostics for non-retryable EOF failures. Focused mock coverage proves that
a transient pipelined zero-byte initialize EOF retries and succeeds. The
prescribed command
`go test -v -count=1 -run '^(TestKBDB|TestMCPStdio|TestWaitForMockProcessTreeExit)' ./internal/cli`
passed, and `golangci-lint run --new-from-rev main` reported zero issues.
The refreshed session-local `250.008-T` task and rubber-duck receipts bind
owned-path digest
`2ec382e72bf6c82587b295cbcf96f4e0ddcfd674e68147d4c05ceb4b46e064bb`,
superseding
`f4f0f783c82f196cfe214d7191c071fa9e4f88468906abdd611a5085b951ce07`, with
`P0=0 P1=0`. OS-backed process-tree containment beyond this retry boundary
remains the separately active P-021 C2 follow-up `85CB1FBE`.

The operator-authorized Option 1 amendment at
`02f010f334244b784dc65e3196cdb475e3dfd0eb` was authorized in the active Ship
session on 2026-12-14 and is a session-local disposition not represented in
the Stage-owned task or plan artifacts. It keeps the Stage spike artifact
verification always-on while gating the live workspace `.bin/kbdb.exe` probe
on `GSD_REQUIRE_REAL_KBDB=1`. The default focused suite therefore skips only
that external binary probe; the MCP stdio mock server and retry/process-tree
tests remain always-on. The focused command passed, the live probe skipped
with the prescribed message, and `golangci-lint run --new-from-rev main`
reported zero issues. The refreshed `250.008-T` session-runtime task and
rubber-duck receipts supersede digest `2ec382e72bf...` and bind owned-path
digest
`784b4fea1385030a5fe3525516b3d2f01ca147473da9c6df572c6bcfea6018de` with
`P0=0 P1=0`.

Flat-leaf delta review at candidate
`f573ff4b50abe2dced946aaa4ff2161753179b03` found no P0 or P1 findings. The
minor duplicated initialize-EOF classification observation is captured as
active P-021 C2 follow-up `1CF798FB`; it is not expanded into this Option 1
change.

The operator-authorized `250.016-T` implementation at
`e273cd0940ffb49257c50d425b2344c21b3ad8d0` adds configurable pre-PR excluded
roots and skips every dot-prefixed directory segment during adapter
discovery. The default exclusions retain `references`, `vendor`, and
`node_modules` while adding `.proof-scratch` and `.worktrees`; custom
`workflow.pre_pr.excluded_roots` entries are loaded from `.gsd/config.yaml`.
The RED phase proved `.worktrees`, `.proof-scratch`, arbitrary hidden roots,
and configured `scratch_out` were incorrectly discovered before implementation.
The complete `internal/preprci` suite then passed, the selective task receipt
passed after clearing the inherited `BACKLOGIT_WORKSPACE_DIR`, and scoped lint
reported zero issues. The bounded post-review fix at
`1a23fd4eb9c195696fb67f9626f914187d7d8b08` added platform-appropriate
case-insensitive matching for configured roots on Windows. The subsequent
review fix at `00fd2bd1b16cd3ac6cfe5117f40eab9b21f41523` replaced byte
lower-casing with segment-boundary `EqualFold` comparison. The final
`1c837a5237f4a264b028745623fab4c5396e9c25` review fix replaced Unicode
string-folding guesses with Windows filesystem identity through `os.SameFile`;
the regression fixture proves a differently cased excluded root is skipped
while a distinct long-s name remains discoverable. The refreshed task and
rubber-duck receipts bind owned-path digest
`9f13b714faf7ae2bda3edd086f0e0da55b1191188fcb9040d82438c2c2092b40` with
`P0=0 P1=0`.

The operator explicitly approved P-021 C4 disposition `ACCEPT_RESIDUAL` for
the excluded Windows junction `os.SameFile` aliasing edge case in
`internal/preprci/substrate.go` (`250.016-T`). The active Ship session records
the disposition on 2026-12-14 UTC, with independently persisted follow-up
boundary `F6E3F216`. This bounded residual risk is
accepted as a follow-up boundary, with no further code changes authorized for
shipment `257-S`.

The bounded documentation delta re-audit at observed revision
`1aed7e6bb5a1f376f0434431091737cb68bebb55` checked the task archive, shipment,
stash, Stage-plan amendment, audit record, and one-hop schema/caller evidence.
It retained `AUDIT_FOLLOWUPS`: end-to-end `excluded_roots` schema and snapshot
propagation need the separately captured C2 expansion `E980C23D`, while the
U15/U16 planning-data reconciliation is captured as `E961015F`. The new
captures were persisted and re-read before this record was amended, and no
in-scope P0/P1 evidence inconsistency remained after the bounded Windows
case-matching fix.

The Phase 1 hosted Linux run at
`5ddc75323fa1455af2ccfcb13e85df0975cbe3e6` exposed a scheduler-sensitive
in-scope failure in the `250.008-T` KBDB EOF fixture. The bounded P-021 C1 fix
at `a994e4ac1852c43c6af9409d5a4f4e3775b94a04` owns the stdout pipe separately
from `cmd.Wait` and synchronizes descendant observation through an explicit
fixture handshake. The targeted regression set passed ten consecutive runs,
scoped lint reported zero issues, and the post-fix flat-leaf delta review
reported no P0/P1 findings. This delta remains inside
`internal/cli/kbdb_direct_mcp_test.go`, one of `250.008-T`'s declared owned
paths. The candidate closure artifacts for this delta were re-audited as a
bounded set: the revised observed code head, close evidence, closure record,
source-stash disposition, and existing follow-up IDs remain mutually
consistent; the outcome remains `AUDIT_FOLLOWUPS`.

## Task Evidence

The implementation commits are historical source anchors. Review-fix commits
`36b6ba0c552be1b297fd0f08960e3ec15e7ccee5`,
`e02b8aea13e958a6f9ed52d6b7486d098efbe6b6`, and
`cd96eb8bb5016c6d86d70aa8cb4b78dd6d372d36`,
`10043d76976d98f7ee2c2df99e18e0c22f34d778`, and
`89615debc874c959c7ba48011ce866866661b720` complete the pre-delta code
state, with bounded review-receipt parsing completed at
`60f2c2c773b02b3fd2f8a85e6b691841c1763aaf` and checkpoint carry-forward
admission completed at `783f7a6a6add8696af25ba0ce653f206d5b021b6`.
The table summarizes the authoritative per-task completion anchors. For
`250.014-T`, the row is the historical task-finish anchor
`f7433818a22f9f431292ebdbd4a1534756c6b37b`; the later immutable
`f4256cf86d8bfb781f58a71e90fed3bfc8e0f90f`,
`7b1fa1e440b6e8b69cbd9bbf894875ac3775a0fb`, and
`235c433fca324ac332a9a7a9dd477aa03d29603e` review-fix heads are covered by
the delta reviews and full scoped regressions, not by rewritten receipts for
the completed task. It does not claim that either runtime receipt payload is
committed. The full passed task and rubber-duck payloads remain at their
canonical session paths and are validated by `workflow pre-pr`.
For `250.014-T`, that current-state validation remains pending until the
shipment's canonical pre-PR run; the `250.014-T` table row below is explicitly
historical.

| Task | Source implementation commit | Task-finish head | Owned-path digest |
|---|---|---|---|
| `250.001-T` | `9ee4968` | `1ed2c44f23ae07dfb9979bb4c6852be77532b6bf` | `59f7760b0776ce66f48ef5c5d39aef91ba8b9ee4fc8c2bd7379b03c7a8be2339` |
| `250.002-T` | `3cf2773` | `d6d03e99e8bf1b7cce8842dd725c8373e1286423` | `c7d64c371b4aa3afb9d9b0960a1e55be5884cc07b4420c97e228c2a9ecae1b6f` |
| `250.003-T` | `5474934` | `baabde43311bea2052d4e4902d30f4e6d141843c` | `a27551cfd078cb7552becfd1dce338f4482eedbc1a3591dde1b559a301d3c991` |
| `250.004-T` | `65a4cb5` | `71595d1318ca7798ebafc0e8a57418584fc077f5` | `774f491f2b41c33f6b494baf06a03c257be28788a76b42f878cc85fbef2d7b4e` |
| `250.005-T` | `5178b6a` | `ca57fe75c350baebf9e6e14d7509f11493e8a9cb` | `fb7fbe529c5b9770218ef73c0468670fcd4bc77aeb1e66b87fbe714014bacec8` |
| `250.006-T` | `929184f` | `70285d93e34d35816dbe2df5697240ca337c9d6a` | `fb7fbe529c5b9770218ef73c0468670fcd4bc77aeb1e66b87fbe714014bacec8` |
| `250.007-T` | `64cf328` | `ea4c57a74977468b1c6080f86a9a0ad5a917960b` | `1ec65823fde175b668f390ea30ed2b51ecb20ef5b17788636116e1658d416c7c` |
| `250.008-T` | `108e091` | `02f010f334244b784dc65e3196cdb475e3dfd0eb` | `784b4fea1385030a5fe3525516b3d2f01ca147473da9c6df572c6bcfea6018de` |
| `250.009-T` | `ab9a9e1` | `bb955ad7f3ef4edacedfb801bc22c646bb92543c` | `0e4fb3a2a5c5ffd73c272eabdc91b346cb04a39c4ac1d0b55569cb138d5f16cf` |
| `250.010-T` | `3f6d9d7` | `5b3c71a8dcb0c3e2fe54d2afe335d28fc464b413` | `f2b2b9af70c61fce2b37ca06be525d32b161fe9e184196a64bbb1d0dd3e2a4e3` |
| `250.011-T` | `18ac830` | `09f9cbd7e15d3f461fff1b5e1df06cb8c266d383` | `129145ca0ffbcab369135d1efe956a33a45a8306f80a77fb545a832c40d0d533` |
| `250.012-T` | `12be970` | `e303f89c4d472680181ab68cd0990d641b483321` | `a2a07308f60dbe466224ac1991b66ad5cc8e8337e0c93a50b8de105057b893a2` |
| `250.013-T` | `85ea0c9` | `a31b8fc2f814010d6316ab0e9370844996f6933e` | `08297c089df7b22486361928863fd6486bfac7d71b84b1c44f460c9d8f95db58` |
| `250.014-T` | `f7433818a22f9f431292ebdbd4a1534756c6b37b` | `f7433818a22f9f431292ebdbd4a1534756c6b37b` | `10df0242bbc5bc6526f5854752429de2b1d5a1bd07d39106f17cab22331c8c02` |
| `250.015-T` | `fce1cb7e69a3f0071091f8d3505b18b803a6adda` | `fce1cb7e69a3f0071091f8d3505b18b803a6adda` | `cb1178a7c1abc17e469c5f5de68b25ef36df001e12496d23ff720c4c0fed1be1` |
| `250.016-T` | `e273cd0940ffb49257c50d425b2344c21b3ad8d0` | `1c837a5237f4a264b028745623fab4c5396e9c25` | `9f13b714faf7ae2bda3edd086f0e0da55b1191188fcb9040d82438c2c2092b40` |
