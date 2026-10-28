---
shipment_id: "221-S"
feature_id: "214-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "a0674c3f160e14ca9e83825a4202fec57ef6cb80"
close_path: "cascade"
close_evidence: "docs/closure/evidence/221-S-214-F-close-evidence.json"
conditions:
  - condition: "Engine-version deviation disclosed: the cascade ran on backlogit 1.12.0, outside the verified 1.11 engine line; the runner's engine_verdict is hard-coded VERIFIED. The disclosure is satisfied here; operator validation of the 1.12.0 cascade semantics remains outstanding (stash 7B196DD3)."
    satisfied: true
    evidence: "docs/closure/221-S-214-F-post-merge-closure.md#close-path-and-engine-verification-deviation"
  - condition: "Linked-deliberation disposition for 046-DL is NOT validated: the close evidence has no pre_close linked_deliberation_disposition snapshot (empty deliberation plan), so DISPOSITION_COMPLETE is not claimed. 046-DL was left queued (not archived); the Stage follow-up and the planner-discovery mismatch are captured. The capture is satisfied; the disposition itself is not validated or claimed."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entries AD3ED956 and D5BEB6E2 and docs/closure/221-S-214-F-post-merge-closure.md#linked-deliberation-disposition-not-validated"
---

# Post-Merge Closure: 221-S / 214-F

PRECURSOR FOUNDATION-1 - agent-safe operation substrate: registry, `gsd op` CLI, and `gsd mcp` stdio transport (stash `86498B64`, `14F4D6F3`, `71200CBB`, `76EBDE6D`, `E171A457`; deliberation `046-DL`).

## Summary

- Feature PR #35 merged to `main` as `a0674c3f160e14ca9e83825a4202fec57ef6cb80` (merge commit, two parents); reviewed HEAD `2ec4daf8f03fd41d8607a78a62c07caac146b4b7`.
- Tasks `214.001-T`..`214.006-T` completed and archived; the ACTIVATE commit `1a93dd9` passed the 8-step index-snapshot gate (staged set exactly 6 files, tree `24f801e` equal to `HEAD^{tree}`).
- Local Correctness review: 0 P0/P1; P2/P3 fixes in `9cb8031`. Copilot review on PR #35: 3 medium findings, all fixed in `2ec4daf` and resolved; P-018 `gsd gate copilot-review` returned PASS. CI (`ci gate`, `test`, `markdownlint`, `pipeline-topology`) green.
- Documentation audit (ship-time audit): `AUDIT_CLEAN` (`docs/reviews/2026-10-28-221-s-documentation-audit-record.md`); the post-merge delta audit is recorded below.
- `shipment-reconcile` `mode: pre` (`expected_status: done`) returned `PROCEED` (`.backlogit/reconcile/221-S-pre-20261028T132915Z.md`): classifier `CASCADE`, qualifying feature set `[214-F]`.
- Step 0(d) agreement check: `agreed`.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach` run exited 0 with postcondition verdict `pass`. `221-S` is archived with `archived_status: shipped` and `214-F` is archived; no direct `backlogit shipment ship` call was made by the operator or Ship (it was invoked only by the cascade runner).
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/221-S-post-20261028T133600Z.md`).

## Close path and engine verification deviation

- P-015 verifies engine semantics only on the `1.11` line. The session's `backlogit` reports `1.12.0`, and the cascade runner sets `engine_verdict` to the constant `VERIFIED`, so that field is not a verification of 1.12.0 (same deviation as the `220-S` closure).
- Independent evidence of correct behavior is the postcondition verdict `pass` (all seven members archived, `221-S` `archived_status: shipped`, no member mutation detected). This checks outcome, not the engine line, so closure is `READY_WITH_CONDITIONS`.
- Operator validation outstanding: stash `7B196DD3` (captured during the `220-S` closure and inherited here; it covers the same 1.12.0 engine-line deviation).

## Linked-deliberation disposition not validated

- The close evidence JSON has no `pre_close.linked_deliberation_disposition` snapshot; its empty `deliberation_plan.entries` and `linked_deliberation_ids: []` are the Go planner's output (`discoverLinkedDeliberations` does not scan description text), not that snapshot. The evidence therefore does not substantiate a completed disposition, and `DISPOSITION_COMPLETE` is not claimed here.
- `046-DL` was omitted from planner discovery and its disposition is unverified (stash `AD3ED956` / `D5BEB6E2`); this closure does not certify a `retained_description_mention` evaluation. Manifest member descriptions mention `046-DL`, but that is an unverified observation, not a completed disposition. `046-DL` stays `queued`; no archive was performed. Any later verification must be labeled retrospective.
- Read-only verification (task `215.006-T`): `backlogit stash get AD3ED956` and `backlogit stash get D5BEB6E2` both return the Stage-authored wording that `046-DL` was omitted from planner discovery with disposition unverified, and that `discoverLinkedDeliberations` (`internal/shipmentclose`) must be updated and verified to support `custom_fields.source_deliberation_id` before that field is recommended or relied on. `.backlogit/stash.jsonl` was not modified by Ship.
- Ship archives a linked deliberation only through the sanctioned disposition step, so Stage decides. Follow-up: stash `AD3ED956` (single-write, so its remediation hint is corrected by stash `D5BEB6E2`, which records that setting `source_deliberation_id` does not fix planner discovery).

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `86498B64`, `14F4D6F3`, `71200CBB`, `76EBDE6D`, `E171A457` | already harvested and retired before execution; nothing further archived |
| Deliberation `046-DL` | disposition not validated against a snapshot; left queued, not archived (stash `AD3ED956`, `D5BEB6E2`) |

## Releasability

Status `READY_WITH_CONDITIONS`. The change adds a CLI surface (`gsd op`, `gsd mcp`) with an empty default registry (no operation is registered or projected), registers the `gsd` MCP server with `tools: []` in `.mcp.json`, and adds the invocation contract to the Ship/Stage agents. `runtime_surfaces.cli: true` applies, so command-validator evidence is recorded.

- Invariants to preserve: `gsd op allowlist` equals `.mcp.json` `mcpServers.gsd.tools` (never `*`); MCP defaults to `false` per operation; the existing 18 CLI commands behave unchanged; `go.mod`/`go.sum` unchanged.
- Pre-deploy audits: none. Deployment path: merge-only; already merged.
- Post-deploy checks: `gsd op list`, `gsd op allowlist`, `gsd mcp` `tools/list` return empty sets; `verify-workspace` exits 0.
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`.
- Healthy signals: `go test ./...` and CI pass on `main`. Failure signals: `TestOperationSubstrateActivationContract` or parity test failures.
- Monitoring plan: CI on `main`. Rollback trigger: contract or parity regression traced to this shipment. Rollback procedure: `git revert` the ACTIVATE commit `1a93dd9` (restores all six commit members together), or revert the whole feature merge commit with `git revert -m 1 a0674c3f160e14ca9e83825a4202fec57ef6cb80`.
- Validation window: until the next Stage harvest (`185-S`). Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on branch `post-merge/214-f-operation-substrate-transport` at merged `main` (`a0674c3`) on 2026-10-28 (UTC), Windows, Go `go1.27.0`. The required probe is `cli-help` (minimum verdict `PASS`).

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `.\gsd.exe --help` after `go build -o gsd.exe ./cmd/gsd` | exit 0; help lists `gsd op` and `gsd mcp` |
| op list | `.\gsd.exe op list --json` | exit 0; `{"operations":[]}` |
| op allowlist | `.\gsd.exe op allowlist --json` | exit 0; `{"allowlist":[]}` |
| mcp tools/list | `gsd mcp` with a `tools/list` request on stdin | exit 0; `{"tools":[]}` |
| workspace verify | `.\gsd.exe verify-workspace --workspace . --json` | exit 0 |
| test suite | `go test ./...` | exit 0; every package `ok` |

Verdict: `PASS`; no release blocker. No manual checkpoints are declared for the CLI surface. The built `gsd.exe` is a Git-ignored local artifact and was not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_FOLLOWUPS` (post-merge delta audit, distinct from the ship-time `AUDIT_CLEAN` above): applied to the closure artifact, session memory (archived), compacted memory, decided plan, plan relocation stub and reconcile reports against the post-merge branch tree. No in-scope inconsistency remains. The follow-ups, stash `20AAEB7B` and `AD3ED956`, are out-of-scope captures and not defects in the audited documents.

## Decisions

- Followed the skill's CASCADE routing with dark-mode destructive-command pre-authorization; the 1.12.0 engine deviation is disclosed, not rewritten as verified.
- Did not archive `046-DL` outside the sanctioned disposition set.
- Plan content now lives in `docs/plans/2026-10-28-operation-substrate-transport-decided-plan.md`; the original path is a relocation stub and the full revision 7 plan is archived under `docs/archive/plans/`.

## Follow-ups

- Stash `20AAEB7B` (low): `gsd op`/`gsd mcp` flag-parsing polish. Stash `AD3ED956` (low): `046-DL` left queued. Stash `D5BEB6E2` (medium): planner/skill deliberation-field mismatch. Stash `7B196DD3` (low): backlogit 1.12.0 engine-line validation. Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-221-s-operation-substrate-compacted.md` |
| Decided plan (new) | `docs/plans/2026-10-28-operation-substrate-transport-decided-plan.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-28-221-s-ship-closure.md`, `docs/archive/memory/2026-10-28-221-s-stage-operation-substrate-reharvest.md`, `docs/archive/plans/2026-09-18-operation-substrate-transport-plan.md` |

Report: 3 files archived (2 memory, 1 plan), 1 plan consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
