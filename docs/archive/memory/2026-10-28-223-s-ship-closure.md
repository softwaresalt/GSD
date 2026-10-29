---
title: "Ship Closure Session Memory: 223-S / 216-F"
doc_type: memory
date: 2026-10-28
agent: ship
shipment_id: "223-S"
feature_id: "216-F"
---

# Ship Closure Session Memory: `223-S` / `216-F` (2026-10-28, UTC 2026-10-29)

* PR #49 merged to `main` as `b82c2710b1435860f2690b18cee969cd591b0f99` (merge commit, parents `716c38b` and `8d7be35`) after four Copilot review rounds; reviewed HEAD `8d7be35`, code-affecting HEAD `aef1195`. The P-018 `gsd gate copilot-review` gate returned PASS (23 findings, 0 unresolved) immediately before merge; CI green.
* Round 4 (operator-authorized): the post-read recheck now records the resolved gsd home per ledger entry and re-resolves directory-vs-archive precedence (`6941e6a`); Copilot then found that `Reader.SetGSDHome` left the ZIP binding set when rebinding to a directory, fixed in `aef1195` as a same-contract completion of the authorized fix.
* Tasks `216.001-T`..`216.005-T` done and archived. Close path `cascade`, postcondition `pass`; `223-S` archived `shipped`, `216-F` archived `done`.
* Follow-up stash captures from the PR: `9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `A602872A`.

## Lessons

* A fix that re-binds shared reader state must also reset the sibling binding it replaces; test the rebind with the old source removed.
* `gsd shipment cascade-close` mutating mode requires `--message` and `--author`.
