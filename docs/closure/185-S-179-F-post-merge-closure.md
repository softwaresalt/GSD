---
shipment_id: "185-S"
feature_id: "179-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "d0011bda982043635d664d87a557222f26aaff91"
close_path: "cascade"
close_evidence: "docs/closure/evidence/185-S-179-F-close-evidence.json"
conditions:
  - condition: "Engine-version deviation disclosed (disclosure only, not a verification): the cascade ran on backlogit 1.12.0, outside the verified 1.11 engine line; the runner's engine_verdict is hard-coded VERIFIED. The disclosure obligation is satisfied here; it is NOT a verification. Operator validation of the 1.12.0 cascade semantics remains outstanding and is tracked by stash D1B35CEC."
    satisfied: true
    evidence: "docs/closure/185-S-179-F-post-merge-closure.md#close-path-and-engine-verification-deviation"
  - condition: "Checkpoint-corpus pin deviation disclosed: the 134-record live checkpoint corpus is not present in the workspace, so 12 fixtures were pinned (7 live, 2 reconstructed torn, 3 synthetic legacy). The capture is satisfied; the full corpus pin itself is outstanding (stash 05D9FA0F)."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 05D9FA0F and docs/reviews/2026-10-28-185-s-primitives-verification-evidence.md"
---

# Post-Merge Closure: 185-S / 179-F

PRECURSOR FOUNDATION-2 - safe operation primitives: atomic write, path containment, fixed-argv exec, bounded reader.

## Summary

- Feature PR #37 merged to `main` as `d0011bda982043635d664d87a557222f26aaff91` (merge commit, two parents); reviewed HEAD `06fb56f5259d9d395a3a3be6121f470c14f5f778`.
- Tasks `179.001-T`..`179.009-T` completed and archived; the primitives live in `internal/ops` (`atomicwrite.go`, `containment.go`, `exec.go`, `boundedreader.go`) for `186-S`, `178-S` and `180-S` to consume.
- Local Correctness review: one P1 (zero-value `BoundedLimits` truncating reads) fixed with a regression test; remaining P2/P3 hardening deferred as stash `02D81D6E`. Copilot review on PR #37: 4 medium findings, all fixed in `06fb56f`, replied to and resolved; P-018 `gsd gate copilot-review --enforcement required` returned PASS. CI (`ci gate`, `test`, `markdownlint`, `pipeline-topology`) green.
- Documentation audit (ship-time): `AUDIT_CLEAN` (`docs/reviews/2026-10-28-185-s-documentation-audit-record.md`).
- Pre-close reconciliation (`mode: pre`, `expected_status: done`) was performed inline: all ten manifest members declared `done` and resident in `archive/`, zero orphans declaring `shipment_id: 185-S`, shipment record `active` (`record-consistent`); classifier `CASCADE`, qualifying feature set `[179-F]`. Outcome `PROCEED`. No `.backlogit/reconcile/` report file was written.
- Step 0(d) agreement check: `not-applicable`. No Pre-Mode report file was written, so there was nothing to agree with. The mutating run performs its own in-process revalidation (a fresh eligibility evaluation and engine re-probe), which is distinct from, and not a substitute for, that check.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach --timeout 1943` run exited 0 with postcondition verdict `pass` (`--poll` confirmed). `185-S` is archived with `archived_status: shipped` and `179-F` is archived. No direct `backlogit shipment ship` call was made by Ship.
- Post-mode check (inline): archive files present for the shipment and all ten members, no deleted archive files in `git status`. Outcome `PROCEED`.

## Close path and engine verification deviation

- P-015 verifies engine semantics only on the `1.11` line. The session's `backlogit` reports `1.12.0`, and the runner sets `engine_verdict` to the constant `VERIFIED`, so that field is not a verification of 1.12.0 (same deviation as the `220-S` and `221-S` closures).
- Independent evidence is the postcondition verdict `pass`. It checks outcome, not the engine line, so closure is `READY_WITH_CONDITIONS`. Operator validation outstanding: stash `D1B35CEC` (specific to this closure). Stash `7B196DD3` tracks the `220-S` deliberation disposition and the runner version probe, not this validation.

## Linked-deliberation disposition

No linked deliberation is recorded in the `185-S` or `179-F` metadata (the decision is a document, `docs/decisions/2026-09-18-shared-execution-architecture-and-portfolio-reslicing-decision.md`, not a deliberation artifact), and the close evidence has no `pre_close.linked_deliberation_disposition` snapshot. `DISPOSITION_COMPLETE` is therefore not claimed; there was nothing to dispose of. No deliberation was archived.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `86498B64`, `14F4D6F3`, `71200CBB`, `C9CD24F3` | harvested before execution; the shipment carries no `source_stash_id`, so nothing further was archived |
| Deliberation (none linked) | not applicable |

## Releasability

Status `READY_WITH_CONDITIONS`. The change adds Go library primitives in `internal/ops` only. No CLI command, MCP operation, registry entry or agent instruction is added or changed, so nothing is activated and no runtime behaviour of the shipped `gsd` binary changes.

- Invariants to preserve: `gsd op allowlist` stays equal to `.mcp.json` `mcpServers.gsd.tools`; existing CLI commands behave unchanged; `go.mod`/`go.sum` unchanged.
- Pre-deploy audits: none. Deployment path: merge-only; already merged.
- Post-deploy checks: `gsd --help` exits 0; `verify-workspace` exits 0; `go test ./...` passes on `main`.
- Rollback: revert merge commit `d0011bd`; no consumer exists yet.
- Owner: the operator (dark mode). Validation window: until `186-S` consumes the primitives.
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on branch `post-merge/179-f-safe-operation-primitives` at merged `main` (`d0011bd`) on 2026-10-28 (UTC), Windows. The required probe is `cli-help` (minimum verdict `PASS`).

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | built `gsd` binary `--help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0 |
| test suite | `go test -count=1 ./...` | exit 0; every package `ok` |

Verdict: `PASS`; no release blocker. No manual checkpoints are declared for the CLI surface. The probe binary was built into the Git-ignored `.proof-scratch/` and not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_CLEAN` (post-merge delta audit): applied to the closure artifact, archived session memory, compacted memory and compound learning against the post-merge branch tree. Identifiers, SHAs, stash IDs and the corpus deviation agree across them and with the ship-time audit record.

## Decisions

- Followed the skill's CASCADE routing with dark-mode destructive-command pre-authorization; the 1.12.0 engine deviation is disclosed, not rewritten as verified.
- Disclosed, rather than silently met, the 134-record corpus requirement; fixtures were reconstructed only where the originals do not exist.
- Moved all nine tasks to active together at claim time rather than one at a time (backlog-state ordering deviation, no effect on code).

## Follow-ups

- Stash `05D9FA0F`: pin the full 134-record corpus once the originals are located (requires deliberation).
- Stash `02D81D6E`: P2/P3 hardening of the primitives (exec output caps and PATH resolution, `Dir` containment, parent-directory fsync, Windows ADS and device names).
- Stash `D1B35CEC`: operator validation of the backlogit 1.12.0 cascade engine line for this closure.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-185-s-safe-operation-primitives-compacted.md` |
| Original archived, not deleted | `docs/archive/memory/2026-10-28-185-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated (no plan is dedicated to `185-S`; shared downstream plans stay live for `186-S`, `178-S`, `180-S`), 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
