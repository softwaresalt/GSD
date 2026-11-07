---
title: "PR 74 round-three reference preservation audit"
description: "Records the final reference-path exception and its native staged-gitlink verification."
doc_type: review
source: docs/reviews/2026-11-07-pr74-round3-reference-delta-audit.md
date: 2026-11-07
plan_revision: 27
review_attempt: 22
shipment_id: "235-S"
audit_outcome: AUDIT_FINDINGS_RESOLVED
observed_parent_commit: "b388adf299b6e782d25fd900b1351e621381b380"
observed_candidate_tree: "9f56a690eff3742f547db0f40c80aeb1bbb80be8"
---

# PR 74 Round-Three Reference Preservation Audit

## Scope and Resolution

The named 15-file candidate addresses review `5815227835`, comment `4503928402`
and thread `PRRT_kwDOVWDC_s607NwQ`. This record is added afterward; it never
identifies its own containing commit.

The status map now permits only the explicitly preserved
`references/reality-check` checkout to disappear from untracked status when
its temporary exclusion is applied. The original staged Git entry remains
saved. Every other pending path, status and digest must remain unchanged.
Segment-boundary checks reject similarly named sibling paths.

Review attempt 22 supersedes the unqualified equality claim in immutable
attempt 21. Prior review and audit records remain historical observations.
The seven backlog summaries consistently select plan revision 27 / attempt 22.

## Native Verification

A private, ignored fixture contained a newly staged `160000` submodule entry.
Index-only removal produced `?? references/reality-check/`. The strict equality
control failed; the exact reference-path exception passed. A similarly named
sibling remained pending and was captured and restored.

The complete-inventory directory stash left the fixture clean. Exact-OID
restoration and canonical Git-index-path restoration recovered the original
Git entry, `.gitmodules`, index semantics, pending state and exclude bytes.
The physical child HEAD, branch attachment, index, gitfile, working bytes and
recovery pin stayed unchanged.

An initial native path error (exit 128) was retained in the evidence. The
successful recipe used the canonical path returned by `git ls-files`, not a
filesystem-normalized backslash path. Independent rubber-duck review verified
the helper and 168 fixture-scoped native commands.

The generated local observation record had SHA-256
`d3c5aa44a8e9e29cb7170703d7a279a3eac8fafbc4a2a9d4046ab88b4ae170af`.
Private fixtures are not publication dependencies and are not included in the PR.
The observations do not prove production atomicity, concurrency or power-loss
durability.

## Readiness Boundary

YAML, Markdown, whitespace, revision/reference propagation and preserved-history
checks passed for the publication delta. No actual preservation or shipment
implementation occurred. The PR body owns current-HEAD readiness, and the
current-HEAD Copilot review and applicable CI must pass before merge.
