# Compacted memory: 185-S safe operation primitives (179-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-28-185-s-ship-closure.md` (Ship closure memory)

## Ship and closure

* Dark mode (P-017) shipment `185-S` / `179-F`; PR #37 merged as `d0011bda982043635d664d87a557222f26aaff91`; closed via the P-015 cascade path with postcondition `pass`.
* Built `internal/ops` primitives: atomic write (`AtomicWriteFile`, `AtomicWriteFunc`), containment (`ResolveContainedPath`, `CheckContainedPath`), fixed-argv exec (`ExecFixedArgv`, per-operation allowlist, shell and batch rejection), bounded JSON reader (`ReadBoundedJSON`, `ParseBoundedJSON`, typed `QuarantineRecord`). Verification evidence: `docs/reviews/2026-10-28-185-s-primitives-verification-evidence.md`.
* Review: local review P1 (zero-value limits) fixed; Copilot 4 medium findings fixed in `06fb56f` and resolved; P-018 PASS.
* Lessons: resolve components in order before applying `..`; default and saturate reader bounds; validate UTF-8 before decoding; the required-enforcement Copilot gate waits roughly 10 minutes for the review.
* Deviation and follow-ups: 134-record corpus unavailable (12 fixtures pinned), stash `05D9FA0F`; hardening stash `02D81D6E`.
