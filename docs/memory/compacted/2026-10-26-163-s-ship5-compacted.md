---
title: "Compacted memory: 163-S / 155-F fail-closed harness gates"
date: 2026-10-26
shipment: "163-S"
feature: "155-F"
doc_type: memory
---

# Compacted memory: 163-S / 155-F

Consolidates `docs/archive/memory/2026-10-25-ship-163-S-halt.md` (the mid-session halt note) with the resumed session.

## Decisions

* Session 1 halted at 155.005-T (no machine-readable skill-to-pack attribution source) and at 155.003-T (red not
  observable because the ten truncated files had already been repaired in commit `208400a`).
* Operator ruling (2026-10-25): everything not tied to an external tool is core; only engram, graphtor and backlogit
  remain capability packs. 155.002-T therefore resolves agent-to-skill references as `INSTALLED`, `KNOWN_TEMPLATE` or
  `DANGLING` (no pack attribution). 155.007-T and 155.008-T closed as not needed; 155.003-T closed on a synthetic-fixture
  red proof. Follow-up stash `8DEEF042` captures the install-model simplification.

## Outcomes

* 155.001-T CI `markdownlint` job, shared scope scripts, fail-closed hook. 155.002-T `agent_skill_references` check.
  155.003-T space-hash truncation guard. 155.004-T required-gate carve-out in the pre-push generators, P-019 v1.41.0.
* PR #10 merged as `157826293b5663ac039bbda37f49ac89b90dc956` after 3 Copilot rounds (all threads resolved).

## Learnings

* Explicit file arguments bypass markdownlint's dot-directory glob skip: the changed-file selector must exclude
  `.backlogit/` and surfaced two latent heading violations in `.github` docs.
* Never render a branch name into a generated hook; resolve it at run time. Use `--`, NUL-delimited lists and scriptblocks
  (not `Invoke-Expression`) for file-name arguments.
* A required-check guard that docs-only PRs skip must be re-run in an always-on job.
* Tests must use portable paths (`../..`), not Windows separators.
