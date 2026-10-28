# Compacted memory: 178-S workspace-authoritative branch resolution (170-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-28-178-s-ship-closure.md` (Ship closure memory)

## Ship and closure

* Dark mode (P-017) shipment `178-S` / `170-F`; PR #41 merged as `a785941c0264fe175a811733a569c1d125237eb9`; closed via the P-015 cascade path with postcondition `pass`.
* Built the branch validator, single two-rung resolver, gate JSON fields, and the registered `gsd op git ensure-branch` operation; the single three-file ACTIVATE commit moved Ship's template and mirror onto the gate's `selected_branch`.
* Review: local P2 fixed; Copilot 8 of 8 fixed in `7858fa0`; P-018 PASS.
* Lessons: the gate was an always-pass stub, so fail closed on every trusted input; strip `GIT_*` redirection and require the repository top level; preserve an owned title alias as `selected_branch`.
* Deviations and follow-ups: five harness-architect tasks lacked a per-task route label; Stage should re-slice the stale Python-era task bodies.
