---
title: "248-S post-merge closure compacted memory"
doc_type: compacted-memory
shipment_id: "248-S"
feature_id: "241-F"
created_at: "2026-11-25T16:50:00Z"
source_archive:
  - "docs/archive/memory/2026-11-25-stage-248-s-wave2-toon-and-output-shaper.md"
  - "docs/archive/memory/2026-11-25-ship-248-s-wave2-toon-and-output-shaper.md"
---

# 248-S Post-Merge Closure Compacted Memory

## Decisions and outcome

Shipment `248-S` delivered Feature `241-F` through PR #120: native Go TOON
SPEC v4.4 encoding, adaptive whole-document JSON fallback, `--format toon`
CLI/MCP projections, the `gsd format toon` adapter, and the TokenMasterX
output shaper. The feature merge is two-parent commit
`a750d5d42ab9213e121e98ca487f86d974c10154`; the final code-affecting HEAD
was `f6624878463a3dab82b45223286e01869518e643`.

The authorized close path is `CASCADE`. The attached mutating
`gsd shipment cascade-close` retry completed with exit 0 and
`postcondition_verdict: pass`; archive, linked-deliberation, P-007, and
post-reconcile checks passed.

## Key verification evidence

- `go vet ./...`, targeted Wave 2 suites, workspace verification, line-ending
  checks, and gate checks passed.
- Uniform checkpoint payload projection measured 22,775 JSON bytes / 5,694
  estimated tokens to 13,450 TOON bytes / 3,363 tokens (`40.94%` reduction).
- `outputshape.ShapePure` reduced 660,827 bytes / 165,207 tokens to 9,600 bytes /
  2,400 tokens without expansion.
- Copilot resolved two valid invariants: empty JSON object keys force
  whole-document JSON fallback, and failed TOON projections preserve the
  original report and exit status.
- PR #120 ended with 0 unresolved Copilot findings and all required checks
  successful.

## Close-operation learning

On Windows, detached `DETACHED_PROCESS` supervision removed the console
handle and stalled Git for Windows ancestry initialization until backlogit's
10-second lineage deadline. The approved remediation was to pre-write the
reachable commit graph and run the mutating close attached with
`--caller-wait 2400`. This completed in one pass and should inform the future
Wave 3 `gsd shipment close-bundle` design.

## Carry-forward and preserved scope

- Workspace carry-forward added the local KBDB Bun shim, MCP posture tests,
  updated reference gitlinks, and the `references/verus-proof` submodule.
- Stash entries `947C9FD0` and `E547CB70` remain active for later waves.
- Deferred Wave 3/4 single-branch Draft PR closure architecture is captured
  as stash `74AF1E14`.

## Archived verbose inputs

- `docs/archive/memory/2026-11-25-stage-248-s-wave2-toon-and-output-shaper.md`
- `docs/archive/memory/2026-11-25-ship-248-s-wave2-toon-and-output-shaper.md`

