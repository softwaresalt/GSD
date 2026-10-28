---
title: "Review-authority foundation: derive admission from the whole record, bind it to the plan, never swallow read errors"
source: docs/compound/2026-10-28-review-authority-admission-pitfalls.md
doc_type: learning
---

# Review-authority foundation: derive admission from the whole record, bind it to the plan, never swallow read errors

**Date**: 2026-10-28
**Context**: Shipment `186-S` / feature `180-F` (`internal/ops` review-manifest normalizer, validator, atomic recorder, consumer inventory), local Correctness review and Copilot review.

## Lessons

* A gate that trusts a manifest's top-level `verdict` and `latest_attempt` can be fooled by stale selection fields. Admission must validate the whole canonical record: the roster entry for `latest_attempt` must agree, and no roster attempt may be newer than the selected one.
* A PASS is only meaningful for one plan. Bind admission to the plan being harvested (`plan_id` and `plan_path`), not just a revision number, or a copied plan retaining another plan's `review_manifest` is admitted.
* When a normalizer reads a core value from an alternate key (`review_cycle`, `cycles`), keep the original key in the preserved extras instead of excluding it by name; a total normalizer must never drop a source field.
* An inventory rule that treats every read failure as "file deleted" silently hides oversize, permission and non-regular-file failures; skip only confirmed non-existent paths and propagate the rest.
* The live corpus differs from the documented one: only four manifests were live and they formed a fourth shape. Pin what exists, disclose reconstructed fixtures, and let the normalizer accept the live shape.
* The required-enforcement Copilot gate again took roughly ten minutes and re-ran after each push.
