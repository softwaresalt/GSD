# 186-S Review-Authority Verification Evidence (180.009-T)

* Shipment: `186-S` (feature `180-F`, tasks `180.001-T`..`180.010-T`)
* Package: `internal/ops` (`reviewmanifest.go`, `reviewvalidate.go`, `reviewrecord.go`, `reviewconsumers.go`)
* VERIFY changes no behaviour and activates nothing. This record was authored before `180.010-T`; the activation landed
  in a subsequent commit that changes five files (the four consumers plus the `.gsd/harness-manifest.yaml` checksum
  refresh of the two `.github` skills). That commit is not named here because a record cannot name its own commit
  or a later one.
* Reviewed-subject note (historical): the evidence covers the tree at `27f948e`, the commit before this evidence
  commit. The GREEN run covered that tree and was re-run after activation: the full `go test ./...` passed on the
  post-activation tree, and the consumer-count test asserts four after activation.
* Behaviour change (deliberate): the previous ADVISORY-with-operator-authorization path in harvest is removed;
  ADVISORY now yields `HARVEST_REFUSED` (fail-closed).
* Builds on the `185-S` primitives (`AtomicWriteFile`, `ResolveContainedPath`, `ExecFixedArgv`, `QuarantineRecord`).

## Exported surface

| Surface | Signature |
|---|---|
| Normalizer | `NormalizeReviewManifest(raw []byte) (CanonicalReviewManifest, *QuarantineRecord)`; `const NormalizerVersion = "1"` |
| Strict validator | `ValidateCanonicalReviewManifest(CanonicalReviewManifest) error` (`ErrManifestNotNormalized`, `ErrManifestInvalid`) |
| Reader and gate | `ReadReviewManifest(root, rel) ReviewManifestResult`; `EvaluateHarvestAdmission(res, planRevision) (HarvestAdmission, reason)` |
| Recorder | `RecordReviewResult(root, ReviewResult) error`; `RecoverReviewRecording(root, manifestRel) (RecoveryOutcome, error)` |
| Inventory | `DiscoverReviewVerdictConsumers(root) ([]string, error)`; `ReviewVerdictMarkers`, `ReviewConsumerSurfaceRoots`, `ReviewConsumerExcludedPrefixes` |

No JSON schema was added under `schemas/`: that directory couples each schema to a versioned mirror, a registry entry
in `internal/schemacontracts` and an embed, which is out of scope for this shipment. The canonical schema is the
`CanonicalReviewManifest` type plus its strict validator.

## RED observation (tests authored and committed before implementation)

Each RED run is `go test ./internal/ops/` with only the new test file present. Every one failed to compile, which is
the expected RED for new APIs (`harness-surface: none`, so no scaffold stubs were added).

| Task | Commit | Observed failure (excerpt) |
|---|---|---|
| `180.002-T` normalizer totality | `ed392ca` | `reviewmanifest_test.go:30:11: undefined: ManifestFamily`, `undefined: ManifestFamilyL`, `undefined: NormalizeReviewManifest`, `FAIL ... [build failed]` |
| `180.004-T` validator and admission | `6ac5a6d` | `reviewvalidate_test.go:29:13: undefined: ValidateCanonicalReviewManifest`, `undefined: ErrManifestNotNormalized`, `undefined: ErrManifestInvalid`, `undefined: ReviewManifestResult` |
| `180.006-T` atomic recorder | `df0844e` | `reviewrecord_test.go:93:46: undefined: ReviewResult`, `undefined: pendingIntentRel`, `undefined: RecordReviewResult`, `undefined: recordSteps`, `undefined: errSimulatedCrash` |
| `180.008-T` consumer inventory | `0eb783e` | `reviewconsumers_test.go:40:14: undefined: DiscoverReviewVerdictConsumers`, `undefined: ReviewConsumerExcludedPrefixes` |

The full RED outputs were captured in the session workspace (`files/red-002.txt`, `red-004.txt`, `red-006.txt`,
`red-008.txt`) and are not committed.

After `180.003-T` compiled, two assertions failed on the first GREEN run and were fixed before the commit:
the live-copy SHA-256 table in the test had unfilled placeholder values, and the live
`2026-09-18-operation-substrate-transport` record (which carries `latest_attempt` but no roster) was classified as
Family A instead of the legacy frontmatter family `L`. The classification now requires `attempts` or `latest_artifact`
for Family A. In the recorder GREEN run the first execution failed only in test setup (a pre-existing roster
referenced an artifact the temp workspace lacked); the setup now materializes referenced artifacts.

## GREEN observation

Command: `go test -count=1 -v ./internal/ops/` -> `ok`, 94 top-level tests passed, 0 failed, 0 skipped.
`go vet ./internal/ops/` and `gofmt -l internal/ops` are clean.

Assertions observed passing (each previously observed failing above):

* normalizer total over all eight fixtures, no field dropped, Family A extras survive
  (`gate_result`, `p0_open`, `review_terminal`, `awaiting_attempt`, `latest_remediation_revision`), JSON accepted;
* 14 quarantine cases (empty, whitespace, binary, YAML scalar, YAML list, unrecognized map, truncated frontmatter,
  unclosed frontmatter, broken YAML, four wrong-type cases, wrong plan revision type) each yield the expected typed
  `QuarantineReason` with `Raw` equal to the input;
* never-panics sweep over every 5-byte prefix and every 17th-byte flip of every fixture;
* the closed eight-key validator rejects all eight pinned manifests while the normalizer accepts all eight;
* strict validation accepts every normalized fixture, refuses forged or zero records (`ErrManifestNotNormalized`),
  enforces ten core-field violations and leaves extras unmodified;
* admission: PASS at current revision `HARVEST_ADMITTED`; superseded, newer, unknown-revision, non-PASS, pre-review,
  absent and zero-value `HARVEST_REFUSED`; quarantine `MANIFEST_QUARANTINED` and distinct from absence;
* recorder: first and second attempt, failure injection before each of five steps for a new and an existing manifest
  (state byte-identical after rollback), simulated crash at each step (manifest never points at a missing artifact,
  orphan artifact only while the intent marker exists, `RecoverReviewRecording` rolls back or forward and is
  idempotent), refusal to overwrite an artifact, path containment, attempt order, revision mismatch, legacy and
  quarantined manifests, pending intent;
* inventory rule over a synthetic repository and the real repository.

## All eight fixtures normalized and validated

Source: `internal/ops/testdata/manifests/`. Each fixture was normalized with no quarantine and then passed
`ValidateCanonicalReviewManifest` without error.

| Fixture | Provenance | Family | `plan_id` | `latest_attempt` | `verdict` | Plan revision |
|---|---|---|---|---|---|---|
| `2026-09-18-operation-substrate-transport-plan-review.md` | byte-exact live copy | L | `operation-substrate-transport` | 2 | PASS | 7 |
| `2026-10-25-stage-harvest-surface-declaration-plan-review.md` | byte-exact live copy | L | `stage-harvest-surface-declaration` | 2 (from `cycles`) | PASS | not recorded |
| `2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md` | byte-exact live copy | L | `core-harness-consolidation-external-capability-packs` | 2 (from `cycles`) | PASS | not recorded |
| `2026-10-27-kbdb-capability-pack-migration-plan-review.md` | byte-exact live copy | L | `kbdb-capability-pack-migration` | 2 (from `cycles`) | PASS | not recorded |
| `2026-09-01-reconstructed-family-a-roster-plan-review.md` | RECONSTRUCTED | A | `reconstructed-roster-one` | 3 | PASS | 4 |
| `2026-09-02-reconstructed-family-a-roster-plan-review.yaml` | RECONSTRUCTED | A | `reconstructed-roster-two` | 1 | FAIL | 2 |
| `2026-09-17-closure-evidence-naming-contract-plan-review.md` | RECONSTRUCTED | B | `closure-evidence-naming-contract` | 2 (from `review_cycle`) | PASS | not recorded |
| `2026-09-18-synthetic-family-c-pre-review-plan-review.yaml` | SYNTHETIC | C | `synthetic-pre-review` | null | none | 1 |

The four live copies are pinned by SHA-256 over their LF-normalized bytes in `reviewmanifest_test.go`.

## Disclosure: reconstructed and synthetic fixtures

**Deviation (disclosed, not silently met):** the task text specifies freezing all seven live manifests. This checkout
holds four live files under `docs/reviews/`, and `git log --all -S` finds no historical copy of the six Family A
manifests or of the Family B manifest; the repository only contains prose describing their key sets.

* The two Family A fixtures (21 top-level keys each) and the Family B fixture (17 keys) are **reconstructed** from the
  documented key sets. Their values are invented and the roster-entry shape (`attempt`, `artifact`, `verdict`,
  `plan_revision`) is an assumption, so passing on them proves compatibility with the documented keys, not with the
  original files.
* The Family C fixture is **synthetic** (`latest_attempt: null`, `latest_artifact: null`, `attempts: []`); no live
  pre-review manifest exists.
* The four live files are a fourth, legacy frontmatter-record shape (`decision`, `verdict`, `cycles`, `plan`) that the
  plan did not enumerate. The normalizer accepts them as family `L`, deriving `latest_attempt` from `cycles` and
  the plan id from the `plan` path when absent. Three of them record no plan revision, so `EvaluateHarvestAdmission`
  refuses them (fail-closed) rather than guessing that their PASS covers the plan's current revision.
* Re-supplying the original manifests only requires dropping frozen copies into `testdata/manifests/`; the
  normalizer is total, so no code change is needed. Capture as a follow-up if the originals are recovered.

`docs/reviews/review-history/` was not read or modified.

## Four-surface consumer count

`DiscoverReviewVerdictConsumers(<repo root>)` returns exactly four surfaces, asserted by
`TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces`:

```text
.github/skills/harvest/SKILL.md
.github/skills/plan-review/SKILL.md
templates/skills/harvest/SKILL.md.tmpl
templates/skills/plan-review/SKILL.md.tmpl
```

The rule is mechanical: tracked files (`git ls-files`) on a harness-surface root (`templates/{skills,agents,
instructions}/`, `.github/{skills,agents,instructions}/`) that contain a verdict marker (`decision: PASS`,
`## Plan Review`, `review_manifest`), minus the named exclusion `.gsd/staging/`. Documentation, plans, backlog state,
Go sources and fixtures are outside the surface roots by rule because they describe or test the gate rather than
execute it. The count was observed at four both before and after the `180.010-T` activation edits.

## Commits

| Task | Commit |
|---|---|
| `180.001-T` | `9cec93a` |
| `180.002-T` | `ed392ca` |
| `180.003-T` | `84b453c` |
| `180.004-T` | `6ac5a6d` |
| `180.005-T` | `4eeddb0` |
| `180.006-T` | `df0844e` |
| `180.007-T` | `f6ba923` |
| `180.008-T` | `0eb783e` (test), `27f948e` (rule) |

Commits for `180.009-T` and `180.010-T` are intentionally omitted: a record cannot name its own commit.
