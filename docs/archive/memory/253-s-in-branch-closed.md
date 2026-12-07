---
shipment_id: 253-S
feature_id: 246-F
phase: in_branch_closed
session_id: ship-253-s-dark-3
anchor_sha: 646e48760f66ee094237ba6b59fb2fc351716ed2
branch: feat/lean-dynamic-review-and-packet-cli
pr_number: 126
---

# 253-S in-branch closure memory

## Outcome

The resumed Ship attempt completed the required bounded diagnostics, refreshed all
stale task receipts, passed the combined pre-PR gate, opened Draft PR #126, and
received green Phase 1 CI. The first in-branch closure attempt archived `246-F`
while its archived status was still `active`. Recovery restored the feature,
applied the valid `queued -> active -> done` lifecycle, archived it with
`archived_status: done`, and reran closure through the pre-authorized CASCADE path.

## Durable decisions

- Preserve the combined contract: one shipment, one branch, one PR, and one merge.
- Keep the immutable code-review anchor at
  `646e48760f66ee094237ba6b59fb2fc351716ed2`.
- Treat P-020 compaction as a closure requirement.
- Record the documentation audit as `AUDIT_FOLLOWUPS`.
- Carry residual findings only through the confirmed stash identities
  `3D4A2BEA`, `8773A812`, `983E1E2D`, `53D9A3CA`, and `D116A777`. The
  transient SAFE_CLOSE diagnosis was superseded by evidence showing that the
  actual cause was `246-F`'s non-terminal archived lifecycle state.

## Verification

- `go test -p 2 ./...` passed.
- `go build ./...` passed.
- Isolated `internal/gates` and `internal/gitops` diagnostics passed.
- `workflow pre-pr` passed with Linux CI recorded as unavailable locally.
- `close-bundle` classified `CASCADE`, verified the engine, completed the
  `backlogit shipment ship` transition, and returned postcondition PASS.
