# Ship closure memory: 180-S / 172-F (SHIP-22, stash 71200CBB)

Dark mode (P-017) run, 5th and final shipment of the Option A sequence `221-S`, `185-S`, `186-S`, `178-S`, `180-S`.

## What shipped

- PR #43 merged to `main` as `53c31cd1ae94cef92751ae4ae46c4958969d2df4` (merge commit, two parents). Reviewed HEAD `17bb196d8d568ca87910369987da754ee7746206`.
- `internal/checkpoint`: single total decision procedure (`ValidateCheckpointPayload`, `ClassifyBytes`), five tokens and the harness/historical origin partition, closed V1 namespace for the create path, duplicate-key detection; the hardened `gsd checkpoint create` adapter; `gsd checkpoint scan [--json]` plus the MCP `checkpoint_scan` operation; typed producer inventory (`schemas/checkpoint-producer-inventory.json`), bounded markers and reconciling verifier; `BacklogitTools` enumerated list.
- Atomic activation commit `4d50a3a` (172.009-T): contract text, Stage and Ship templates and mirrors, both registries, `.mcp.json`, `{{BACKLOG_TOOLS_GUARDED}}`, markers, manifest checksums refreshed from staged blobs; `git write-tree` equalled `HEAD^{tree}`.

## Process notes

- TDD order held for the three `harness-surface:harness-architect` tasks (172.005-T, 172.013-T, 172.015-T): RED suites existed and were observed per test (go test -run per test, each ERROR with its own `not implemented:` marker), then the `harness-ready` label with evidence, then implementation. This fixes the 178-S process deviation.
- Go adaptation of the Python-era marker convention: a stub panic aborts the whole test binary, so each roster test is run individually; the marker is the stub function name.
- Policy interpretation: a TERMINAL record with no `schema_version` is the non-blocking legacy bucket, a NON-TERMINAL one is blocking malformed (task 172.001-T listed missing `schema_version` as malformed; the plan names `LEGACY_NO_SCHEMA_VERSION` as a class).
- Local review (Security, Correctness, Schema-CLI-Docs Coupling): one P1 (policy prose still claimed inertness) and the in-scope P2/P3 fixed in `ad6ef70`. Copilot: 2 high findings (invalid/symlinked store treated as empty; symlinked subdirectory skipped), fixed in `17bb196`, replied and resolved; P-018 PASS re-run immediately before the merge was a pre-merge gate result only: PR #43 merged at `17:46:11Z`, before its first completed review of `17bb196` (`5687267699` at `17:53:10Z`), so verified current-HEAD review coverage did not exist at merge. Remediations in shipment `222-S` (branch commits): `PRRT_kwDOVWDC_s6xP74M` in `c02742a`; the `5687267699` legacy-record reconciliation finding in `455a09e`. CI green.
- Deferred (P-021 C2): stash `730C7684` (Orchestrator `backlogit/*` wildcard still grants raw create), stash `0CAF7F21` (verifier cannot see unmarked raw-create producers).

## Closure

- `gsd shipment cascade-close --classify-only` selected `CASCADE` (qualifying set `[172-F]`); the mutating `--detach` run exited 0 with postcondition `pass`. No agent- or operator-issued direct `backlogit shipment ship` call; the `gsd` cascade runner invoked it itself, as recorded in the close evidence. `180-S` archived as shipped, `172-F` archived.
- backlogit is 1.12.0 (verified engine line is 1.11): disclosure carried forward, stash `D1B35CEC`.
