# 185-S Ship closure session memory (179-F)

* Dark mode (P-017); shipment `185-S` (`179-F`, tasks `179.001-T`..`179.009-T`); cursor after `221-S`.
* Built `internal/ops` primitives: `AtomicWriteFile`/`AtomicWriteFunc`, `ResolveContainedPath`/`CheckContainedPath`, `ExecFixedArgv`, `ReadBoundedJSON`/`ParseBoundedJSON` + `QuarantineRecord`. Evidence: `docs/reviews/2026-10-28-185-s-primitives-verification-evidence.md`.
* PR #37 merged as `d0011bda982043635d664d87a557222f26aaff91`; closed via the P-015 cascade path (`gsd shipment cascade-close`, postcondition `pass`).
* Review: local Correctness review found one P1 (zero-value `BoundedLimits` truncating reads) fixed with defaulting; Copilot raised 4 medium findings (link-then-`..` containment, extra shell names, `MaxInt64` limit overflow, invalid UTF-8), all fixed in `06fb56f` and resolved; P-018 PASS.
* Lessons: resolve path components in order (links before a following `..`) rather than cleaning first; a bounded reader must default its bounds and saturate lookahead arithmetic; validate UTF-8 before `encoding/json`, which silently substitutes U+FFFD; `--enforcement required` waits for Copilot review, which arrives about 10 minutes after PR creation.
* Deviation: the 134-record checkpoint corpus is absent from this checkout; 12 fixtures were pinned (7 live, 2 reconstructed torn, 3 synthetic legacy). Follow-up stash `05D9FA0F`; hardening stash `02D81D6E`.
