# 221-S Shipment Documentation Consistency Audit Record

* Shipment: `221-S` (feature `214-F`, tasks `214.001-T`..`214.006-T`)
* `last_code_affecting_head`: `9cb8031` (observed revision audited; this record never names its own commit)
* Instruction applied: `.github/instructions/shipment-documentation-audit.instructions.md`
* Reviewer: Ship applied the instruction directly against the branch tree (`git show` / `git grep` on the audited revision)

## Outcome

`AUDIT_CLEAN`

All ten categories were applied to the documentation surfaces the shipment touched: the
`### Operation Substrate Invocation Contract (P-001 / D1)` subsection inserted at the end of
`## Role Boundary (NON-NEGOTIABLE)` in `templates/agents/_ship.agent.md.tmpl`,
`templates/agents/_stage.agent.md.tmpl`, `.github/agents/_ship.agent.md` and
`.github/agents/_stage.agent.md`, plus the `.gsd/harness-manifest.yaml` checksum entries for the two
installed mirrors.

* The four insertions are byte-identical text and each sits immediately before the next `##` heading.
* The documented commands exist and behave as written: `gsd op list`, `gsd op allowlist` and
  `gsd mcp` resolve in the built binary, and `internal/ops` exists on the branch tree.
* The documented rule (`gsd op allowlist` equals `.mcp.json` `mcpServers.gsd.tools`) is asserted by
  `TestOperationSubstrateActivationContract` in strict mode and passes.
* Manifest checksums for both mirrors equal the SHA-256 of the committed LF blobs (ACTIVATE gate steps 1-8 passed).
* The introduced text uses no `{{...}}` placeholders.
* Shipment, feature, task and deliberation identifiers (`221-S`, `214-F`, `214.001-T`..`214.006-T`, `046-DL`) resolve consistently.
* No stale TODO or pending wording was introduced.

No other documentation surface (README, CHANGELOG, `docs/`) was touched by the shipment code changes.

## Deferred follow-ups

Commit `2ec4daf` (after the audited revision) changed only Go code and tests in response to three Copilot review findings; it touched none of the audited documentation surfaces, so the audit outcome stands.

None captured by this audit. Local correctness review produced P2/P3 findings: the P2 items and the invalid-id P3 were fixed
(handler panic recovery, opaque handler errors, null id on invalid request id). The remaining P3 usability notes on
`gsd op run` / `gsd mcp` flag parsing were captured as stash `20AAEB7B` (P-021 C2 capture, provisional priority low).
