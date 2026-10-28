# 178-S Ship closure session memory (170-F)

* Dark mode (P-017); shipment `178-S` (`170-F`, tasks `170.001-T`..`170.015-T`); cursor after `186-S`.
* Built: `internal/gates/branch.go` (validator V1-V12 plus option-like invariant, two-rung `ResolveExpectedBranches`, shipment reader, `EvaluateBranchTopology`), `internal/gitops` (`gsd op git ensure-branch --shipment <ID>`, CLI-only), gate JSON fields `resolution_source` / `selected_branch` / `expected_branches` on pass and block, `--workspace` flag, audited `--force`, and `docs/pipeline-topology-gate.md`.
* ACTIVATE (`170.013-T` + `170.014-T`): one commit, three files (Ship template, installed mirror, one manifest checksum), run under the index-snapshot gate; `HEAD^{tree}` equalled the recorded `git write-tree`.
* PR #41 merged as `a785941c0264fe175a811733a569c1d125237eb9` (merge commit, two parents); closed via the P-015 cascade path (`gsd shipment cascade-close`, postcondition `pass`).
* Review: local P2 (reserved name `HEAD`) fixed in `d4b4087`; Copilot 8 findings (6 high, 2 medium) all fixed in `7858fa0`, replied to and resolved; P-018 PASS.
* Deviations: the Go gate was an unconditional pass, so the first real check was introduced here; the five `harness-surface:harness-architect` tasks had no per-task harness-architect route label (Ship authored RED itself in `170.011-T`); `170.008-T` found no live `018-S` / `020-S` / `025-S` records. Follow-up: Stage should re-slice the stale task bodies.
