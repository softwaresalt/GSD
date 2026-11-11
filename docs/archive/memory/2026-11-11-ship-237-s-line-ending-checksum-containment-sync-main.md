---
title: "Ship closure memory for 237-S / 230-F"
doc_type: memory
date: "2026-11-11"
agent: ship
shipment_id: "237-S"
feature_id: "230-F"
observed_revision: "d000b636c8cd0ee9b65a87aa524f2ec01f5e656a"
---

# Ship Closure Memory: 237-S / 230-F

This is a historical closure-execution summary, not a recovery cursor.
PRs #83, #84, and #85 are merged; implementation heads are `b84d4fb`
and `cc9525c`. The feature's four tasks are complete. The separate closure
PR still requires current-HEAD local review, CI, engaged Copilot completion,
and the explicitly pre-authorized merge-commit delivery.

The rebuilt CLI selected CASCADE on backlogit 1.13.0 with repository YAML.
Pre-reconcile and Step 0(d) agreement passed. The authorized destructive
close exited 0 at 2026-11-11T08:18:45Z with native postconditions pass.
Feature, four tasks, and shipment are archived; shipment archived status
is shipped. No deliberation or stash was archived by Ship.

An extra worker index-hash assertion paused on the engine's staged
shipment rename. Ship accepted this authorized target change without
rerunning cascade. After the original queue lock was released, its absent
target refused reacquisition. Empty disposition and post-mode completion
used the normal lock on the archive-resident shipment. This disclosed
lock-path/lifetime deviation does not claim continuous pre-close custody.
Final backlog/index/protected-byte invariance passed; disposition completed
with zero archivals, and post-mode returned PROCEED with zero deletions.

Canonical evidence:
`docs/closure/237-S-230-F-post-merge-closure.md` and
`docs/closure/evidence/237-S-230-F-close-evidence.json`.
Reconcile reports are under `.backlogit/reconcile/237-S-*`.

Seven existing follow-ups remain active and unchanged:
`5C1888FB`, `28320D0E`, `399B5BEE`, `45CCBF59`, `264A3836`,
`A20B041A`, `5A8ADF7B`. Historical planning claims remain Stage-owned.
Compiled compatibility defaults are 1.11/1.12; YAML enables 1.13.
All CLI checks run from the intended repository cwd while explicit-target
consumer wiring is deferred. KBDB is unavailable under the operator waiver;
TEMP/TMP are not overridden.

P-020 selects this completed release's Stage and Ship memory only.
The three foreign reference paths remain unstaged. No source, test,
configuration, Stage plan, decision, or review edit belongs to this closure.
