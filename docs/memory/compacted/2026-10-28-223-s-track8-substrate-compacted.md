# Compacted memory: 223-S Track 8 operation substrate projection (216-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-28-223-s-stage-track8-substrate-verification.md` (Stage memory)
* `docs/archive/memory/2026-10-28-223-s-ship-closure.md` (Ship closure memory)

## Ship and closure (UTC 2026-10-29)

* PR #49 merged as `b82c2710b1435860f2690b18cee969cd591b0f99` (merge commit, parents `716c38b` and `8d7be35`) after four Copilot review rounds and a P-018 `gsd gate copilot-review` PASS; CI green.
* Tasks `216.001-T` to `216.005-T` done: installed-workspace surface resolution, review ops registration, verify-workspace containment, hold-aware eligibility, activation of docs/config/manifest.
* Round 4: recheck re-resolves directory-vs-archive home precedence (`6941e6a`); `SetGSDHome` clears the ZIP binding on directory rebind (`aef1195`).
* Close path `cascade` (classifier `CASCADE`, runner `engine_verdict` literal `VERIFIED`, postcondition `pass`); linked-deliberation disposition unverified.
* Follow-up stash captures: `9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `A602872A`.

## Lessons

* Re-binding shared reader state must reset the binding it replaces; test the rebind with the old source removed.
* Mutating `gsd shipment cascade-close` requires `--message` and `--author`.
