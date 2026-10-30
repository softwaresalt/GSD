---
title: "Ship Session Memory: 226-S / 219-F — CAP-7 Cascade-Close Engine Compatibility Registry and Probe"
description: "Ship execution and post-merge closure memory for shipment 226-S (dark mode, batch 2 of 4)"
doc_type: memory
date: 2026-10-30T07:20:00Z
agent: ship
shipment_id: "226-S"
feature_id: "219-F"
---

# Ship Session Memory: `226-S` / `219-F`

## Execution

* Branch `feat/cap-7-cascade-close-engine-compatibility-registr`; shipment claimed, `post_claim` topology verified (sole active shipment).
* Tasks (dependency order) and commits: `219.001-T` `629d1ae` (engine registry + verify-workspace drift probe), `219.003-T` `36a75ee` (cascade verification + INV-12 planner), `219.002-T` `d473cb7` (contemporaneous probe + re-probe + pre_close fields), `219.004-T` `60f5a09` (authorize/timeout helpers, supersession, recover hardening), `219.005-T` `f5a0098` (policy/skill/runbook/manifest).
* Implementation was delegated to general-purpose agents per task; RED evidence was compile or assertion failures, then GREEN with `go vet`, `go test -count=1 ./...`, `gofmt -l`.
* Local review (Correctness + Evidence Consistency): one P1 found (non-Windows `IsProcessAlive`, pre-existing, deferred). In-scope fixes in `d2da20d` (fail-closed child-index and shared-reference scans, torn-lock recover refusal, stdout truncation downgrade, 9 doc-accuracy fixes).
* PR #57: two Copilot reviews with one fix cycle (initial review on `3018894`: 1 P2, untrusted journal streams in recover, fixed in `ae9c1c2`; re-review on `ae9c1c2` reported no open issues); P-018 PASS at `ae9c1c2`; CI green; merged as `5ddd22ef6d2328fa488a2047967af358037a6158` (merge commit, two parents).

## Closure

* `gsd shipment cascade-close --classify-only` -> `CASCADE`, engine `VERIFIED` on the `cli` surface (backlogit 1.12.0, `718e710`) recorded contemporaneously in the pre_close evidence record (first closure with real probe fields).
* Mutating `--detach` run exited 0, postcondition `pass`, `mutation_state: completed`; `226-S` archived `shipped`. No linked deliberations (disposition set empty).
* P-021 deferred stash entries: `48FCA1E1`, `C980195A`, `45BC65BD`, `A06AEEE1`, `883C5ABE`, `3C45433A`.

## Lessons

* `gsd.exe` is locked by running MCP processes: rename the running binary (`Move-Item gsd.exe gsd-prev.exe`) then rebuild.
* The Go `--detach` path runs the engine in-process; there is no supervisor/`never_started` yet (`A06AEEE1`).
* A Copilot review of new file-reading helpers will ask for Lstat/non-regular/SameFile hardening; build it in up front.
