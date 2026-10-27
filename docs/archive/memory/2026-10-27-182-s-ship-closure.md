# Session memory: 182-S Ship closure (operation transport spike, 176-F)

Date (UTC): 2026-10-27. Agent: Ship, dark mode (`DARK_MODE_ACTIVE`, scope `182-S`, `183-S`, `167-S`; `merge_approval_pre_authorized: true`, `admin_fallback_pre_authorized: false`).

## Flow

* Preflight: `pipeline-topology` `pre_claim` passed (dag-root `declared_root`), no active Ship checkpoint, worktree clean, harness `HARNESS_READY` (`NO_SURFACES_REQUIRED`, all five tasks `harness-surface:none`). Branch `feat/182-s-operation-transport-spike`; shipment claimed; `post_claim` passed.
* Tasks in dependency order: `176.001-T`, `176.002-T`, `176.004-T`, `176.003-T`, `176.005-T`. Telemetry `begin` returned `disabled`, so no telemetry was carried.
* Measurements: Go scratch modules (`cli`, `hand`, `sdk`) over one throwaway registry; Python wheels via `pip download --only-binary=:all: --python-version 3.10 --platform win_amd64 --platform any`.
* Prototype: registry projection with `MCP` flag, hand-rolled and go-sdk v1.8.0 servers, Go parity test, local MCP configuration, F7 observation script. All under Git-ignored `.proof-scratch/182-s-transport-<ts>/`; torn down at `176.003-T`. Nothing committed from it.
* Findings artifact: `docs/spikes/2026-09-18-gsd-operation-transport-findings.md`; verdict `COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27`.

## Decisions and learnings

* Recommendation: hand-rolled JSON-RPC-over-stdio MCP server inside the existing binary; the go-sdk v1.8.0 option raises the Go floor to 1.25.0, adds 13 module-graph entries and about 7.5 MB (scratch) / 15,068,736 bytes of Python wheels.
* The brief named `jsonschema/v6` as a direct dependency, but `go.mod` declares `yaml.v3` and `modernc.org/sqlite`; the findings record the discrepancy.
* Review (Evidence Consistency and Correctness personas) found 2 P2 and 4 P3, all fixed in scope. Copilot round 1: 3 threads (2 fixed, 1 captured as deferred `E171A457`: 184-S parity rule versus F7 projection allowlist); round 2 clean.
* Mistakes to avoid: PowerShell `Set-Content`/`-replace` on a CRLF file did not match `$` anchors (use the edit tool); parallel `create` calls fail when the parent directory is created in the same batch; `backlogit move --status done` archives the task immediately, so task `.backlogit/archive` files change again on `update --commit`.

## Outcome

Feature PR #25 merged as `52eae3f80fdec2a08a33fc0d722167d85f33a59a`. Close path: `cascade` (classifier `CASCADE`, engine `VERIFIED`, postcondition `pass`). 184-S is not harvested here; Stage owns that.
