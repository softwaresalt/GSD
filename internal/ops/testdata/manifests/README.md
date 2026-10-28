# Review-manifest compatibility fixtures (180.001-T)

Frozen inputs for the review-manifest normalizer (`internal/ops/reviewmanifest.go`). They are never
regenerated from live data. Nothing under `docs/reviews/review-history/` was read or modified.

| Fixture | Provenance | Shape |
|---|---|---|
| `2026-09-18-operation-substrate-transport-plan-review.md` | **byte-exact** copy of the committed live `docs/reviews/` file (HEAD blob, LF) | live frontmatter record: `decision`, `verdict`, `latest_attempt`, `plan_revision` |
| `2026-10-25-stage-harvest-surface-declaration-plan-review.md` | **byte-exact** live copy | live frontmatter record: `decision`, `cycles`, `plan` |
| `2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md` | **byte-exact** live copy | live frontmatter record |
| `2026-10-27-kbdb-capability-pack-migration-plan-review.md` | **byte-exact** live copy | live frontmatter record |
| `2026-09-01-reconstructed-family-a-roster-plan-review.md` | **RECONSTRUCTED** (21 keys, frontmatter form) | Family A attempt roster |
| `2026-09-02-reconstructed-family-a-roster-plan-review.yaml` | **RECONSTRUCTED** (21 keys, pure YAML) | Family A attempt roster |
| `2026-09-17-closure-evidence-naming-contract-plan-review.md` | **RECONSTRUCTED** (17 keys) | Family B cycle record, named after the manifest governing `175-S` |
| `2026-09-18-synthetic-family-c-pre-review-plan-review.yaml` | **SYNTHETIC** | Family C: `latest_attempt: null`, `latest_artifact: null`, `attempts: []` |

## Disclosure

The original six Family A manifests and the Family B manifest are not present in this checkout or its git
history (`git log --all -S` finds only plan/decision prose describing their key sets). The two Family A
fixtures and the Family B fixture are therefore **reconstructed** from the documented key sets in
`docs/plans/2026-09-18-review-authority-foundation-plan.md`; their values are invented and their roster
entry shape (`attempt`, `artifact`, `verdict`, `plan_revision`) is an assumption. The Family C fixture is
synthetic by definition (no live pre-review manifest exists). Only the four live copies are real data.

The four live `docs/reviews/` files do not match Families A, B or C exactly; they are a fourth, legacy
frontmatter-record shape that the normalizer also accepts. Byte-exact fixtures are pinned by SHA-256 in
`reviewmanifest_test.go`; `.gitattributes` pins this directory to LF so checkout never alters the bytes.
