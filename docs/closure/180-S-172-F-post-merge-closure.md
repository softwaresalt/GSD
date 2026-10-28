---
shipment_id: "180-S"
feature_id: "172-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "53c31cd1ae94cef92751ae4ae46c4958969d2df4"
close_path: "cascade"
close_evidence: "docs/closure/evidence/180-S-172-F-close-evidence.json"
conditions:
  - condition: "DISCLOSURE ONLY, not engine validation: the cascade ran on backlogit 1.12.0, outside the verified 1.11 engine line, and the runner's engine_verdict is hard-coded VERIFIED. satisfied: true records only that this deviation is disclosed and tracked as stash D1B35CEC (opened by the 185-S closure); it is NOT a verification and does not discharge the P-015 engine-semantics prerequisite, which remains an operator-owned open item (operator validation of the engine line is not recorded and is not claimed)."
    satisfied: true
    evidence: "docs/closure/180-S-172-F-post-merge-closure.md#close-path-and-engine-verification-deviation"
  - condition: "Disclose that the Orchestrator agent still declares the backlogit wildcard (.github/agents/_orchestrator.agent.md and its template), so its frontmatter still names the raw backlogit_create_checkpoint tool; the Orchestrator is not a checkpoint producer and the .mcp.json backlogit server grant no longer exposes the raw tool to any client that honours it. Captured as stash 730C7684 for Stage; the narrowing itself is outstanding."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 730C7684 and PR #43 Local Review Readiness follow-ups"
  - condition: "Disclose that the producer inventory verifier proves marker-to-entry reconciliation only and cannot see an unmarked raw-create producer elsewhere; the structural tests additionally assert the tool declarations and registries of every inventoried surface. Captured as stash 0CAF7F21 (requires deliberation) for Stage; widening producer discovery is outstanding."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 0CAF7F21 and PR #43 Local Review Readiness follow-ups"
---

# Post-Merge Closure: 180-S / 172-F

SHIP-22 - checkpoint `resume_hint` producer guarantee, author-time validation and historical-record compatibility policy (stash 71200CBB).

## Summary

- Feature PR #43 merged to `main` as `53c31cd1ae94cef92751ae4ae46c4958969d2df4` (merge commit, two parents); reviewed HEAD `17bb196d8d568ca87910369987da754ee7746206`.
- Tasks `172.001-T`..`172.015-T` completed and archived. Delivered: the historical-record classification policy (`CHECKPOINT_LEGACY_HINTLESS_RESOLVED`, `CHECKPOINT_ACTIVE_HINTLESS`, `CHECKPOINT_RECORD_MALFORMED`; `abandoned` terminal); `internal/checkpoint` (`ValidateCheckpointPayload` and `ClassifyBytes`, the hardened `gsd checkpoint create`, `gsd checkpoint scan [--json]` with the MCP `checkpoint_scan` operation, the typed producer inventory `schemas/checkpoint-producer-inventory.json` with bounded markers and the reconciling verifier, and the enumerated `BacklogitTools` list).
- TDD order: RED suites `172.008-T`, `172.011-T`, `172.012-T`, `172.014-T` were observed failing per test (each `ERROR` with its own `not implemented:` marker) before `172.005-T`, `172.013-T` and `172.015-T` received the per-task `harness-ready` label with evidence and were implemented. This removes the process deviation recorded in the 178-S closure.
- ACTIVATE (`172.009-T`) was one commit (`4d50a3a`) of seventeen files: the Checkpoint Payload Contract (instruction and template), Stage and Ship templates and installed mirrors with producer markers, both backlog registries (`create_checkpoint` -> `gsd checkpoint create --state-dump-file`), `.mcp.json` (`backlogit` grant enumerated without raw `backlogit_create_checkpoint`; `gsd` grant `["checkpoint_scan"]`), the `{{BACKLOG_TOOLS_GUARDED}}` declaration and its `verify.go` rendering, the install-harness variable table, the inventory, and the manifest. Five tracked installed files were refreshed from staged blobs: the index-bound parity check matched every staged-blob SHA-256, and `git write-tree` (`4bacc92f`) equalled `HEAD^{tree}` after the commit. `.mcp.json`, the templates and the schema are not manifest-tracked and are recorded as such by `TestManifestReportsNoDriftForActivatedSurfaces`.
- Review: local review (Security, Correctness, Schema-CLI-Docs Coupling) found one P1 (the classification policy still said it prohibits nothing) and in-scope P2/P3 findings, all fixed in `ad6ef70` (null optional fields absent, single bounded scan read that never follows links, duplicate-marker violation, batch-shim refusal in the default runner, opened-handle identity check, top-level usage, CHANGELOG, manifest note). Copilot review on PR #43: 2 high findings (an invalid or symlinked store treated as empty; a symlinked subdirectory skipped), both fixed in `17bb196` with regression tests, replied to and resolved. P-018 `gsd gate copilot-review --enforcement required` returned PASS on the final HEAD, re-run immediately before the merge. That is a pre-merge gate result, not verified current-HEAD review coverage: PR #43 merged at `17:46:11Z`, before its first completed review of `17bb196` (`5687267699` at `17:53:10Z`). Findings from that review, thread `PRRT_kwDOVWDC_s6xP74M` and the legacy-record reconciliation finding, are remediated in shipment `222-S` (branch commits, merge-integrated later): `c02742a` and `455a09e` respectively. CI (`ci gate`, `test`, `markdownlint`, `pipeline-topology (ambient)`, `detect code changes`) green. The normal merge path succeeded; no admin fallback was used.
- Pre-close reconciliation (`mode: pre`, `expected_status: done`, report `.backlogit/reconcile/180-S-pre-20261028T174659Z.md`): all sixteen manifest members as expected, zero orphans, shipment record `active` (`record-consistent`); classifier `CASCADE`, qualifying feature set `[172-F]`. Outcome `PROCEED`.
- Step 0(d) agreement check: NOT verified. The close-evidence record carries the top-level `classifier_verdict` (`CASCADE`) and `feature_id` (`172-F`, the only feature member), which are consistent with the pre report, but this is an informal observation and not a substitute for the prescribed comparison; it is not claimed as `agreed`.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 and the mutating `--detach --timeout 2010` run exited 0 with postcondition verdict `pass`. `180-S` is archived with `archived_status: shipped` and `172-F` is archived. No agent- or operator-issued direct `backlogit shipment ship` or `backlogit_ship_shipment` call was made; the `gsd` cascade runner itself invoked `backlogit shipment ship`, as recorded in `post_close.bundle.command_executed` of the close evidence.
- Post-mode check (report `.backlogit/reconcile/180-S-post-20261028T175000Z.md`): archive files present for the shipment and all sixteen members, no deleted archive files. Outcome `PROCEED`.

## Close path and engine verification deviation

- P-015 verifies engine semantics only on the `1.11` line. The session's `backlogit` reports `1.12.0`, and the runner sets `engine_verdict` to the constant `VERIFIED`, so that field is not a verification of 1.12.0 (same deviation as the `185-S`, `186-S` and `178-S` closures).
- Independent evidence is the postcondition verdict `pass`. It checks outcome, not the engine line, so closure is `READY_WITH_CONDITIONS` and the first closure condition is a disclosure-only record, not a verification. The prerequisite stays open until the operator validates the line or records an explicit disposition. Operator validation outstanding: stash `D1B35CEC`.

## Decisions

- Policy interpretation (disclosed): task `172.001-T` listed a missing `schema_version` among the malformed classes, while the governing plan names `LEGACY_NO_SCHEMA_VERSION` as a corpus class. The implemented and documented rule is: a TERMINAL record without `schema_version` is the reported, non-blocking legacy bucket; a NON-TERMINAL one is blocking `CHECKPOINT_RECORD_MALFORMED`. A JSON `null` in an optional field of a historical record is treated as absent.
- Go adaptation of the Python-era RED marker convention: a stub panic aborts the whole test binary, so each roster test was run individually and its marker is its stub function name; evidence is in the task comments.
- Registration of `checkpoint/create` (CLI-only) and `checkpoint/scan` (MCP) is in the `checkpoint` package `init`, so `ops.DefaultRegistry().ProjectionAllowlist()` equals `.mcp.json` `gsd` tools in every binary and test.
- Fixed all Copilot findings and in-scope local findings (P-021 C1). Deferred, with captured entries and no thread: stash `730C7684` (Orchestrator wildcard) and stash `0CAF7F21` (unmarked producer discovery). Accepted P3: non-`.json` files in the checkpoint store are not records and are not scanned.

## Linked-deliberation disposition

The close evidence reports a deliberation plan with zero entries (`applied_count: 0`). The shipment description mentions `046-DL` only as provenance of the re-harvest. `DISPOSITION_COMPLETE` is therefore not claimed; there was nothing to dispose of, and no deliberation was archived.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `71200CBB` | not present in the active stash (consumed at harvest); the shipment and feature carry no `custom_fields.source_stash_id`, so nothing was archived |
| Deliberation (none linked) | not applicable |
| Follow-up stashes `730C7684`, `0CAF7F21` | captured during the build (Ship capture-only, P-021 C2) for Stage |

## Releasability

Status `READY_WITH_CONDITIONS`. The change adds the `checkpoint` package, the `gsd checkpoint` command, one MCP-projected operation, and rewires Stage and Ship (and their templates) to create checkpoints only through the guarded adapter while narrowing the backlogit tool grants.

- Invariants to preserve: `gsd op allowlist` stays equal to `.mcp.json` `mcpServers.gsd.tools` (`["checkpoint_scan"]`); `.mcp.json` `backlogit` tools stay equal to `checkpoint.BacklogitTools` and never contain `backlogit_create_checkpoint` or a wildcard; exactly one raw-allowed inventory entry (the adapter implementation); the installed and template Checkpoint Payload Contract blocks stay byte-identical; the five tracked installed files keep their manifest checksums.
- Pre-deploy audits: none. Deployment path: merge-only; already merged.
- Post-deploy checks: `gsd --help` exits 0; `gsd verify-workspace` exits 0; `gsd checkpoint scan` exits 0 on the live store; `go test ./...` passes on `main`.
- Rollback: revert the feature merge commit `53c31cd` with `git revert -m 1 53c31cd`, which removes the activation, the adapter, the scanner, the verifier and every dependent test together. Reverting only the activation commit `4d50a3a` is NOT a complete rollback: later commits (`activation_test.go`, `corpus_audit_test.go`, the review remediation) reference `BacklogitTools` and assert the activated configuration, so the checkpoint tests would no longer compile or pass. A partial rollback is also the intermediate state the activation invariant forbids.
- Owner: the operator (dark mode). Validation window: until Stage resolves stashes `730C7684` and `0CAF7F21`.
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on branch `post-merge/172-f-checkpoint-resume-hint` at merged `main` (`53c31cd`) on 2026-10-28 (UTC), Windows. The required probe is `cli-help` (minimum verdict `PASS`).

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | built `gsd` binary `--help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0 |
| op allowlist | `gsd op allowlist` | `checkpoint_scan`, equal to `.mcp.json` tools |
| live corpus scan | `gsd checkpoint scan` | exit 0; records 7, valid 7, legacy 0, blocking 0 (observed, not asserted) |
| adapter end-to-end | `gsd checkpoint create` against a scratch `backlogit` workspace | hintless payload refused (`CHECKPOINT_RESUME_HINT_MISSING`, nothing written); specific-hint payload recorded and then classified by `scan` |
| test suite | `go test -count=1 ./...` | exit 0; 28 packages `ok`, no failures |

Verdict: `PASS`; no release blocker. No manual checkpoints are declared for the CLI surface. Probe binaries and the scratch workspace were created under the Git-ignored `.proof-scratch/` and not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_CLEAN`. The shipment audit applied every category to the instruction, agent templates and mirrors, CHANGELOG, manifest note and registries before readiness (stale "inert" wording was found and fixed in `ad6ef70`); this post-merge delta re-audit applied the same categories to the closure artifact, the archived and compacted memory, and the compound learning, checked against the candidate tree of this closure branch built on observed revision `main` at `53c31cd`. Identifiers, SHAs and stash IDs agree across them and with the PR readiness block, apart from the PR block's reviewed HEAD, which is the pre-merge HEAD `17bb196` by design.

## Follow-ups

- Stash `730C7684`: narrow the Orchestrator `backlogit` wildcard to the enumerated list (Stage-owned).
- Stash `0CAF7F21`: detect unmarked raw-create producers in the inventory verifier (requires deliberation, Stage-owned).
- Stash `D1B35CEC`: operator validation of the backlogit 1.12.0 cascade engine line (pre-existing).

## Compaction (P-020)

`compact-context` `target: all` was applied non-destructively to the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-180-s-checkpoint-producer-compacted.md` |
| Original archived, not deleted | `docs/archive/memory/2026-10-28-180-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
