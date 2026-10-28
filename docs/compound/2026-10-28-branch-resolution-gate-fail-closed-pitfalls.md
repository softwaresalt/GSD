---
title: "Branch resolution: a gate that always passed hid the missing contract; fail closed on every input the gate trusts"
source: docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md
doc_type: learning
---

# Branch resolution: a gate that always passed hid the missing contract; fail closed on every input the gate trusts

**Date**: 2026-10-28
**Context**: Shipment `178-S` / feature `170-F` (`internal/gates/branch.go`, `internal/gitops`, `gsd gate pipeline-topology`, Ship template and mirror), local code review and Copilot review.

## Lessons

* The 15 task bodies still described the retired Python implementation (`FilesystemTopologyReaders`, `ShipmentState`, unittest loader), while the Go `pipeline-topology` gate was an unconditional pass with no checks. Re-slice stale task bodies before execution; the contract is the plan plus the live code, not the task prose.
* The first real check in a formerly always-pass gate must be fail-closed on every input it trusts: an unresolved shipment, an unknown current branch, a record that is a link, a non-shipment artifact, or a record whose id differs from the requested one all have to block. Each was a fail-open path in the first revision.
* A resolver that must be exact for an explicit contract can still preserve an already-owned title alias as `selected_branch`; otherwise a verbatim-comparing consumer halts a supported resumption.
* Git is not confined by its working directory. Strip `GIT_DIR`, `GIT_WORK_TREE` and friends from the child environment and require the workspace to be the repository top level before any `switch`.
* A validator described as a superset of git's rejections needs `HEAD` rejected explicitly; `git check-ref-format --branch` rejects it and a detached checkout reports it as the current branch.
* An operator `--force` over a real BLOCK needs a durable audit record and must fail closed when the record cannot be written.
* The ACTIVATE index-snapshot gate (staged set exact, no unstaged diff, SHA-256 of the staged blob, one manifest entry, `write-tree` then `HEAD^{tree}`) is cheap to script and caught nothing only because every step ran before the commit.
* The Copilot gate again re-armed after each push; the first review arrived about ten minutes after the PR opened and needed an explicit wait.
