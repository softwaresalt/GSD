# Compacted memory: 224-S Track 8 follow-up hardening (217-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-29-224-s-stage-track8-substrate-hardening.md` (Stage memory)
* `docs/archive/memory/2026-10-29-224-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-29)

* Harvested `224-S` / `217-F` from seven deferred stash entries (`9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `02D81D6E`, `A602872A`, `730C7684`; all archived after duplicate scan and PR-ID reconciliation) into tasks `217.001-T`..`217.005-T`; plan `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` (revision 7, PASS) and deliberation `docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md`.
* PR #51 took seven Copilot rounds. Design outcomes: OS-released kernel lock on `<manifest>.review.lock` (flock + `O_NOFOLLOW` + `SameFile` on Unix; share-mode-0 `CreateFile` with no `DELETE_ON_CLOSE` on Windows), lock path derived from the canonical manifest identity and never dereferenced; `ErrAtomicWriteParentSync` contract with intent-parent, rollback and recovery directory syncs; `cmd.Dir = resolvedDir` for exec; plan-dir and crash-before-`MkdirAll` recovery cases.
* Gates: resolver `HARNESS_READY`, SHIP-8 size composition PASS (M:4, S:1), pre_claim topology pass.

## Ship and closure (UTC 2026-10-29)

* PR #52 merged as `f753ad750b673f2fd0cd8a17c98387bd0fa51feb` (merge commit, parents `11eb9f2` and `f79ccb7`) after three Copilot rounds and a P-018 PASS on `f79ccb7`; CI green (Linux job covered the flock path).
* Tasks `217.001-T`..`217.005-T` done: `d1aec5c` bounded bundle streaming, `aa175e8` fail-closed hold scan, `65daf54` per-manifest review lock, `2fd4e88` exec/atomic-write/recorder/containment hardening, `c4455f9` Stage review-tool grants and Orchestrator narrowing with manifest checksums.
* Review: 0 P0/P1 locally; Copilot round 2 found the manifest-path-"." lock escape, fixed in `f79ccb7` (regression test); round 1 findings deferred (`03D7E481` hard-link lock leaf, `A0FBAC76` new-directory durability).
* Close path `cascade` (classifier `CASCADE`, runner `engine_verdict` literal `VERIFIED`, postcondition `pass`); no linked deliberations.
* Deferred stash captures: `03D7E481`, `C084040D`, `AA7B7BB0`, `33C5D598`, `9C58AB4D`, `FD7DA424`, `A39F430D`, `AED6CCCD`, `543A568A`, `A0FBAC76`.

## Lessons

* Bound a derived lock path to the workspace before any filesystem call; a manifest resolving to the root makes `Dir(root)` escape.
* Cross-compile a Linux test binary and run it under WSL to exercise Unix-only lock code from Windows.
* `verify-workspace` `skipped=12` is the recorded workspace baseline; the plan's `skipped: 0` is not attainable here.
