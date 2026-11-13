---
title: "Ship Session Memory: 238-S / 231-F post-merge closure"
description: "Ship dark-mode post-merge closure of 238-S / 231-F after feature PR #89: recovery, approved cascade-close, reconciliation, compaction"
doc_type: memory
date: "2026-11-13"
timestamp_utc: "2026-11-13T17:37:20Z"
agent: ship
feature_id: "231-F"
shipment_id: "238-S"
---

# Ship Session Memory — `238-S` / `231-F` post-merge closure

- Feature PR #89 merged as `014b78734338dca7e1ecb2186255467485e44c11`
  (`last_code_affecting_head` `35a63c8de4efff1e373446e7e39e2f7c119b8f59`).
- Recovery: scan reported zero blocking/legacy records; the single
  `ship`-owned active checkpoint `checkpoint-20261113-165038.json` was
  operator-selected and operator-confirmed (a local, uncommitted checkpoint
  file), restored with
  `ENGRAM_DEGRADED` summarize-only pruning, then resolved alone.
- Lifecycle topology gate passed on `post-merge/238-s-post-237-s-engine-compatibility-reference`.
- Pre-close report content equals the `--classify-only` evidence
  (`CASCADE`, qualifying `[231-F]`, engine `VERIFIED` 1.13.0 CLI), but it was
  authored before the lock hold, so the Step 0(d) agreement is a disclosed
  deviation, not recorded as `agreed`. Later review amendment (2026-11-13T17:50:31Z,
  after this snapshot's timestamp): follow-up `382E0D40` was captured
  for it during closure-PR review.
- Operator-approved destructive `gsd shipment cascade-close` ran detached
  (`--timeout 2010`, budget `B = 2010 s`), polled to exit 0, postconditions
  `pass`; run duration about 203 s. Lock held across the run and released
  with its in-memory token.
- Empty-set linked-deliberation disposition and post-mode: `PROCEED`.
- All 15 operator-listed source stash entries were already archived by Stage;
  Ship archived none. `backlogit sync` indexed 696 artifacts.
- Next: closure artifact, closure PR, local readiness, Copilot gate, merge.
