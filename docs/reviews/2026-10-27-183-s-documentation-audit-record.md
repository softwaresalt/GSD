---
title: "Documentation Audit Record: 183-S conformance isolation spike (177-F)"
description: "Committed audit evidence record for shipment 183-S, produced under .github/instructions/shipment-documentation-audit.instructions.md"
doc_type: review
date: 2026-10-27
shipment: "183-S"
feature: "177-F"
audit_outcome: "AUDIT_FINDINGS_RESOLVED"
last_code_affecting_head: "d086881ca689bf39ac03d06a48acbc200d5d96a9"
---

# Documentation Audit Record: `183-S` (`177-F`)

This record names only immutable observed state. It never names its own commit; current-HEAD readiness is owned by
the PR body (`## Local Review Readiness`), per the instruction's anti-self-referential rule.

* **Outcome**: `AUDIT_FINDINGS_RESOLVED`. The categories are defined only in
  `.github/instructions/shipment-documentation-audit.instructions.md` and are not restated here.
* **Observed revision**: `last_code_affecting_head` in the frontmatter, the final feature head (the last commit that changed the findings artifact before merge). The record originally named `b5a713a`, which predated the Copilot round 1-3 corrections (`2bf6587`, `64f923b`, `d086881`: `env -i` scope, I5/I7 scope, I5/I6 host-execution and acquisition-boundary disclosures); the closure PR re-names it to the corrected revision and the bounded delta re-audit of those corrections is recorded here. The closure PR additionally corrects the `protected_symlinks`/`protected_hardlinks` scope wording (Copilot review `5663519730`), covered by the closure's own delta re-audit.
* **Surfaces audited**: `docs/spikes/2026-09-18-conformance-isolation-findings.md`,
  `docs/spikes/2026-09-18-conformance-isolation-i1-gate.md`, the shipment and task backlog records, and this record.
  The probe workflow existed only between commits `7a9298d` (creation) and `6946859` (removal), so the branch tree
  carries no workflow change. No instruction, agent, skill, template or schema changed.
* **Reviewers**: Evidence Consistency Reviewer (branch-tree reading; RC1-RC7 independently verified, zero P0/P1),
  Security Reviewer and Correctness Reviewer (both ran without shell access, so their log-dependent claims were
  re-checked by the shipping agent against the four Actions run logs; zero P0 confirmed, the one P1 was a
  tooling-limitation statement, not a defect).
* **Findings resolved before readiness (in scope)**: UTC/local date note; push-trigger security posture (token,
  allowlisted env-only message handling, branch-name filter, history retention); `~/.docker/config.json` wording
  (presence only, content unread); I5 and I6 scope qualifiers; I7 single-observation and non-independent checksum
  disclosure; `CLEANUP_DISPATCH` label clarified as push-triggered; gate-ordering wording tied to commits; CI
  markdownlint MD041 failure on the heading-free gate file resolved by adding a `# I1 Gate` heading (one `I1_GATE:`
  line preserved; the plan's literal "exactly one line" wording deviated and is disclosed in the findings).
* **Out-of-scope findings captured**: hosted-review round 1 raised two probe-expansion requests (I5 byte-immutability
  probe; I7 per-hop GET and second-run re-probe; I5/I6 re-run inside the sandbox), captured as deferred stash entries `A5D05CAC`, `16E0FDC9`, `E03C7881` and `5B65BA9C`
  (P-021 C1). Their in-scope wording fixes (`env -i` scoped to variable scrubbing, I5 and I7 scope statements) were
  applied. The missing verdict manifest reference
  (`docs/reviews/2026-09-18-conformance-isolation-spike-plan-review.md`) is cited only by archived task bodies, not by
  this shipment's artifacts, and is a Stage-owned data-currency note (no deferred entry created).
* **Deferred follow-up IDs**: `A5D05CAC`, `16E0FDC9`, `E03C7881`, `5B65BA9C`.
* **Note on lifecycle wording**: the shipment and feature records are `active` until the post-merge closure
  sequence; this is the expected pre-merge state. Task completion moved task files to `.backlogit/archive/`.
