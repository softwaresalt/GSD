# Compacted: 166-S / 158-F (SHIP-8) closure

Source: `docs/archive/memory/2026-10-26-166-s-ship-closure.md`

* PR #19 merged as `dfbfbf4a31c087c38a35d54a345b3959c1648a93`; CI green; 2 Copilot findings fixed in `34fc006`.
* Cascade-close attempt 1 failed (transient Windows `Access is denied` on atomic rename of 158-F; partial `shipped` write left in the working tree). Evidence preserved unedited as `docs/closure/evidence/166-S-158-F-close-evidence-attempt1-failed.json` (SHA-256 `0B2F8A749EBB2B436A146129BCB5A71E37123E80C718E7E414241C90CED3738F`).
* Recovery: restored `.backlogit/` to HEAD, resynced, reran: attempt 2 of 3 passed (CASCADE, engine VERIFIED, postcondition `pass`).
* Learning: after a failed cascade-close, compare the working tree to HEAD; a failure past the shipment status write leaves partial state that must be reverted before the rerun.
