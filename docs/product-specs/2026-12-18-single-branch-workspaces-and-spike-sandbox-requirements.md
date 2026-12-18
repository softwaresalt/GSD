---
title: "Single-Branch Workspaces and Retention-Managed Spike Sandboxes: Requirements"
description: "Requirements for removing worktrees from GSD entirely: one branch per physical workspace, and spike experiments run in a git-ignored, retention-managed, non-executable-by-default in-workspace sandbox with allow-listed execution and an optional WSL container runner."
doc_type: spec
source: "docs/product-specs/2026-12-18-single-branch-workspaces-and-spike-sandbox-requirements.md"
date: "2026-12-18"
created_at: "2026-12-18T06:20:00Z"
scope: deep
handoff_status: ready_for_stage
dark_factory_ready: false
source_stash_ids:
  - "7E21051A"
stash_refs:
  - "7E21051A"
source_research:
  - "docs/scratch/2026-12-15-gsd-architectural-and-structural-evaluation.md"
  - "internal/gates/topology.go"
  - "templates/policies/workflow-policies.md.tmpl"
  - "templates/self-install/agents/_stage.agent.md.tmpl"
requirement_ids:
  - R1
  - R2
  - R3
  - R4
  - R5
  - R6
  - R7
  - R8
  - R9
  - R10
---

# Single-Branch Workspaces and Retention-Managed Spike Sandboxes: Requirements

## Problem Frame

GSD has repeatedly lost time to linked git worktrees that interfere with the
parent checkout: the P-016 topology gate halts on any extra registered worktree,
detached app prewarm worktrees collide with it, and the only sanctioned extra
worktree (a time-boxed Stage spike/research worktree) keeps the exception, and
its failure modes, alive. A physical directory can hold one open branch at a
time anyway, so a worktree adds risk without adding a capability the workflow
needs.

The operator decided to remove worktrees from the model and to replace the one
legitimate use, spike experiments, with a contained, expiring sandbox inside the
workspace. Parallel Stage and Ship work is supported only by using separate
physical workspaces.

## Settled Decisions

| ID | Decision | Source |
|---|---|---|
| D1 | A physical workspace holds exactly one branch at a time. GSD does not create, use, or tolerate additional worktrees, including for Stage spike/research. Parallel Stage and Ship work requires a separate physical workspace. | operator |
| D2 | Spike experiments run in a git-ignored sandbox directory inside the workspace root, not in a worktree. | operator |
| D3 | Everything under the sandbox is automatically cleared after a retention period. The default is 7 days. | operator |
| D4 | The sandbox is never indexed by Engram or any other tool and is never part of any test harness. | operator |
| D5 | The default sandbox is non-executable. Making it executable is an opt-in, allow-listed option. | operator |
| D6 | A true container sandbox is an additional option, using WSL containers because Docker is no longer available. It is retired by the same retention mechanism. | operator |
| D7 | Split `pr_mode` is sequential within one workspace: Stage works on `plan/{capability_slug}`, then Ship works on `feat/*` after the plan merges. Combined mode is unchanged. | operator |
| D8 | `chore/` shipments are no longer supported. Closure work is committed as the tail of the draft PR that also carries the shippable work. | operator |
| D9 | GSD supports only Git workspaces that have a remote. A repository with no `origin/HEAD` is not an accommodated configuration. | operator |

## Requirements

* **R1: Worktrees are prohibited without exception.** The topology gate rejects
  every registered worktree other than the current workspace, including a clean
  Stage spike or research worktree. P-016 states the rule without a Stage
  carve-out.
* **R2: A spike sandbox root exists inside the workspace.** `gsd spike create`
  creates `.gsd/spikes/<spike-id>/` with a manifest recording `created_at` and
  `expires_at` (UTC), the mode (`inert` or `executable`), and the runner
  (`directory` or `container`).
* **R3: The sandbox root is git-ignored.** The install writes the ignore rule and
  verifies it as effective, and `gsd spike create` refuses to run in a Git
  workspace that would not ignore the path.
* **R4: Retention is automatic.** The default is 7 days, configurable in
  `.gsd/config.yaml`. `gsd spike gc` removes expired sandboxes and also runs at
  session start and at Ship closure. It deletes only manifest-recognized
  sandbox directories under the root, refuses links and reparse points and any
  path that escapes the workspace, bounds total size, and records each deletion.
* **R5: The sandbox is invisible to scanners.** One exclusion registry is
  consulted by Engram indexing, KBDB, the test-graph and selective-regression
  tooling, test discovery, and the diff, line-ending, and markdown gates.
* **R6: The default sandbox is non-executable.** GSD tooling does not run
  anything from it. An executable sandbox requires an allow-list of commands in
  config. Allow-listed commands run with fixed argv, a scrubbed environment, a
  timeout, and a working directory contained to the spike.
* **R7: A container runner is optional.** `spike.runner: container` runs the
  spike in a WSL container that mounts only the spike directory. It does not
  assume Docker, and retention retires the container together with the
  directory.
* **R8: Policy and generated surfaces are cleaned up.** The Stage spike/research
  worktree exception is removed from P-016, the Stage and Ship role boundaries,
  the concurrency instruction, and the constitution references. The spike
  skill and templates direct experiments to the sandbox. Installed copies are
  regenerated from templates.
* **R9: Stage and Ship stay coherent in one workspace.** Stage and the topology
  gate refuse to start staging in a workspace whose current branch is bound to
  an in-flight Ship branch, and tell the operator to use a separate physical
  workspace.
* **R10: Migration never destroys data.** Existing worktrees cause a P-016 halt
  with clear guidance. GSD never removes a worktree automatically.

## Scope Boundaries

In scope: the gate, config, CLI, retention, exclusion registry, policy and
template changes above.

Out of scope: a container image or orchestration platform beyond the minimal
WSL runner; changing the resolver's branch derivation; removing `chore/` title
alias derivation (tracked separately); any change to Backlogit.

## Runnable Acceptance Checks

| ID | Check | `saw_red` before | `green_after_red` after |
|---|---|---|---|
| AC1 | A gate test registers a clean spike worktree and asserts a P-016 block. | The gate exempts it. | The gate blocks it. |
| AC2 | `gsd spike create` in a temp git workspace creates the manifest and `git check-ignore` confirms the path is ignored; it refuses when the ignore rule is absent. | The command does not exist. | Both assertions pass. |
| AC3 | `gsd spike gc` with an injected clock removes a spike older than 7 days, keeps a fresh one, honors a configured period, and refuses a symlinked or escaping entry. | No sweep exists. | All four cases pass. |
| AC4 | Fixture tests assert the sandbox path is excluded from the Engram, test-graph, test-discovery, and gate scans. | The path is scanned. | The path is skipped. |
| AC5 | Running a command from an inert sandbox is refused; an allow-listed command runs; a non-listed command is refused. | No restriction exists. | The three outcomes hold. |
| AC6 | On a machine with WSL, `spike.runner: container` runs an allow-listed command in a container mounted to the spike directory only, and the sweep retires it. Skipped, not failed, where WSL is unavailable. | No runner exists. | The container is created and retired. |
| AC7 | `render-self --check`, `verify-workspace`, `stage verify --json`, and a repository search show no remaining spike worktree exception text. | Exception text exists. | None remains. |
| AC8 | A topology test in a workspace bound to an in-flight Ship branch asserts Stage start is refused with separate-workspace guidance. | Stage can start. | Stage is refused. |

## Assumptions and Open Questions

* **Deferred:** Engram's ignore mechanism must be confirmed before R5. The
  Engram CLI was unavailable in the session that wrote this spec.
* **Deferred:** the total-size cap for the sandbox and the exact measurement
  point for retention (creation time, with an explicit extension command, is the
  proposed default).
* **Deferred:** the WSL container base image and network policy. The proposed
  default is no network and a single read-write mount of the spike directory.
* **Assumed:** Windows long-path limits are handled by the existing
  workspace-local temp conventions.

## Handoff

Stage this spec through a normal stage operation: deliberate only on the
deferred questions, then plan and harvest the requirements above. The matching
stash entry names this document by exact path so P-011 carry-forward keeps it
with the entry.
