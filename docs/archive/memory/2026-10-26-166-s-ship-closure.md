# Session memory: 166-S / 158-F post-merge closure (SHIP-8)

## Outcome

Feature PR #19 merged as `dfbfbf4a31c087c38a35d54a345b3959c1648a93`. Closure ran under dark mode on `post-merge/158-f-ship8-stage-sizing-enforcement`.

## Key events

* Attempt 1 of `gsd shipment cascade-close` failed: `backlogit shipment ship` wrote 166-S `shipped` and then failed with `persist item 158-F commit ... move temp over destination ... Access is denied` (transient Windows file-handle contention). Evidence record SHA-256 `0B2F8A74...CED3738F` finalized as `post_close` / `postcondition_verdict: fail`.
* Recovery per `docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md`: moved (never edited) the record to `...-attempt1-failed.json` with a byte-identical hash, restored `.backlogit/` to HEAD, removed the stray uncommitted `archive/158-F.md`, ran `backlogit sync`.
* Difference from 223-S: here `mutation_state` was not `none`; the shipment record had already been flipped to `shipped` in the working tree. The restore to HEAD reverted that partial write before attempt 2.
* Attempt 2 of 3: classify-only exit 0 (CASCADE, VERIFIED), mutating exit 0, `postcondition_verdict: pass`.

## Learnings

* Cascade-close can leave a partial working-tree write when the rename fails; always compare `git status` to HEAD before attempt 2.
* Attempt-1 pre-mode report (`166-S-pre-20261026T061248Z.md`) is kept as an audit record next to the attempt-2 report.
