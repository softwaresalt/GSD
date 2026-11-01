---
title: "Ship Closure Memory: Shipment 231-S / Feature 224-F"
description: "Ship session memory for the post-merge closure of 231-S / 224-F"
doc_type: memory
date: 2026-11-01
agent: ship
shipment_id: "231-S"
feature_id: "224-F"
---

# Ship Closure Memory: `231-S` / `224-F`

* PR #71 merged as `d91364be595b279c952b6bc7ad5e60dcd8db27e5` (merge commit, two parents `aa9dc09` and `793199f`) after three Copilot review rounds (3, 1 and 1 findings), a P-018 PASS on `793199f`, and green CI (the `copilot-review (P-018)` job failed while the review was pending and passed on a same-HEAD re-run).
* Code: `224.001-T` (`9553352`), `224.002-T` (`7e970cb`), `224.003-T` (`2a02506`), `224.004-T` (`b62be1b`), `224.005-T` (`1327a6c`, `815dbc4`); local review-fix commit `092f4f6`; Copilot review-fix commits `ea757b0` (round 1: Ship readiness wording, `--force` audit on passing gate, audit directory sync) and `793199f` (round 2: unterminated audit tail).
* Deferred stash: `F9AD98A6`, `1211C319`, `DDB1E557`, `712B7D3C`, `587D82C1` (captured before the PR) and `08ED26C7` (round 3 review-body finding on hard-linked audit destinations, dispositioned with `Copilot-Review-Body-Disposition: 5726631503`). All 11 source stash entries were already archived by Stage harvest.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED`, detached run then poll exit 0 (105.6 s command duration), postcondition `pass`, no linked deliberations.
* Lessons: a captured out-of-scope finding is `READY_WITH_FOLLOWUPS` only when no independent blocker remains; capture the `file-lock` token in the same process that uses it or the lock cannot be released without `-Force`; a ci-gate `needs:` list asserted by a markdownlint-scope test must change together with the workflow; `git checkout main` aborts on an uncommitted stash entry, so `git pull --ff-only` then ran on the feature branch and fast-forwarded it to the merge commit, which is harmless but confusing.
