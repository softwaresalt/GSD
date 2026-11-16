---
title: "Compacted 243-S / 236-F Stage and Ship memory"
doc_type: memory
date: "2026-11-16"
shipment_id: "243-S"
feature_id: "236-F"
observed_revision: "05134134fc3fc69980a93feab471e189529f2da9"
---

# 243-S / 236-F Compacted Memory

## Completed Scope

Stage harvested Wave 1 (Option 1) intake entries (`826368E0`, `4CBA8629`,
`00EAD67D`, `60FD0764`) and Stage-handback remediation (`50212CA6`, `8B30C0D7`)
into feature `236-F` and eight width-isolated tasks (`236.001-T` through
`236.008-T`) under shipment `243-S`. Ship delivered:

- `236.001-T`: `FormatUpdateStatus` in `internal/version/version.go` (semver
  normalization via `bundle.NormalizeSemver` before `bundle.IsValidSemver`,
  comparison via `bundle.CompareSemver`, build-metadata stripping for prerelease
  detection, and table-driven tests in `internal/version/version_test.go`).
- `236.002-T`: `runVersion` update-check extension in `internal/cli/cli.go`
  (`3s` timeout, `--no-update-check` / `GSD_NO_UPDATE_CHECK`, `--release-url` /
  `GSD_RELEASE_URL` validation rejecting non-HTTPS/non-loopback HTTP, userinfo,
  and query/fragment delimiters including empty `?` and `#`, offline graceful
  line-1-only fallback, hermetic test guards in `internal/cli/cli_test.go` and
  `cmd/gsd/main_test.go`, and `--no-update-check` in `.github/workflows/release.yml`).
- `236.003-T` & `236.004-T`: `/gsd-show-dag-queue` skill and prompt shim
  (`templates/skills/gsd-show-dag-queue/SKILL.md.tmpl`,
  `templates/prompts/gsd-show-dag-queue.prompt.md.tmpl`, and installed mirrors
  in `.github/`), honoring `BACKLOGIT_WORKSPACE_DIR`, `features.shipments`,
  adapter-aware `backlogit` + `backlog-md` scans, and queued-only `pre_claim`
  probing.
- `236.005-T` & `236.006-T`: `/gsd-dark-mode` skill and prompt shim
  (`templates/skills/gsd-dark-mode/SKILL.md.tmpl`,
  `templates/prompts/gsd-dark-mode.prompt.md.tmpl`, and installed mirrors in
  `.github/`), codifying `P-017` dark-factory execution, configured Copilot
  enforcement/wait/disabled `--operator-reason`, full review pagination,
  bot-only `resolveReviewThread`, conditional non-GitHub lifecycle routing,
  HEAD-change re-review, and explicit `merge_approval_pre_authorized` checks.
- `236.007-T` & `236.008-T`: `install-harness/SKILL.md` Config Write-Back table
  repair and `1.4.0` documentation, `_orchestrator.agent.md.tmpl` naming fix,
  `.github/agents/_orchestrator.agent.md` route sync, `.gsd/harness-manifest.yaml`
  registration + `STATUS_ACTIVE` + checksum updates, `verifyworkspace` count
  updates, operator-authorized `references/*` gitlink commit, and
  Stage-handback `DOC-01` table-pipe remediation on `242-S` closure (`8B30C0D7`).

Feature PR #104 merged at `2026-11-16T08:05:26Z` as
`05134134fc3fc69980a93feab471e189529f2da9` with `last_code_affecting_head`
`86325983b33cc7f7d7f788da32a14bb67098c928` and reviewed feature HEAD
`23d629df42d57cc29ab71aca77c8db3fe5d4d15b` after 4 actionable Copilot review
rounds (`12` findings resolved/dispositioned, `0` unresolved) and 6/6 green CI
checks.

## Closure Outcome and Lessons

Pre-close classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine (`5d47e8d`).
Ship checkpoint `checkpoint-20261116-080647.json` preserved the awaiting-approval
state across the destructive-approval gate, was restored under `ENGRAM_DEGRADED`,
summarized from `state_dump`, and resolved at `2026-11-16T08:17:41.626572Z`.
Inside an in-memory lock hold on `.backlogit/queue/243-S.md` (acquired
`2026-11-16T08:18:24Z`), Ship authored the Pre-Mode report, confirmed Step 0(d)
`agreed`, executed detached pre-authorized `gsd shipment cascade-close --timeout 1875`
(`326.11 s`, exit `0` on poll #3, `mutation_state: completed`,
`postcondition_verdict: pass`), recorded `DISPOSITION_COMPLETE` (`037-DL`
`already-archived`, `0` archival calls), verified `PROCEED` in Post-Mode, and
released the lock (`LOCK_RELEASE_EXIT=0`). All 9 manifest members (`236-F` +
`236.001-T`..`236.008-T`) carry `archived_status: done` and `243-S` carries
`archived_status: shipped`.

Lessons:
- Prerelease version strings (`1.7.0-rc.1`) must check for `-` (after stripping
  `+build` metadata) so prereleases equal to or newer than the latest tag are
  never misreported as "current stable version".
- URL validation for release overrides must reject empty `?` / `#` delimiters
  (`u.ForceQuery` and `strings.ContainsAny(val, "?#")`), not only non-empty
  `RawQuery` / `Fragment`, before path-joining `/releases/latest`.
- Unattended PR thread resolution must verify the originating comment author is
  a bot before calling `resolveReviewThread`, preserving human-authored threads.

The canonical records are `docs/closure/evidence/243-S-236-F-close-evidence.json`
and `docs/closure/243-S-236-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Active in `.backlogit/stash.jsonl` on the committed branch for Stage triage:
`0A2BA2DE` (`internal/deploy/deploy.go` URL/semver/redirect bounds), `6E3E768E`
(`install-harness/SKILL.md` pre-existing Status Variables table split & Step 4.4
item 8 expansion), and `50F5C620` (`.github/prompts/install-harness.prompt.md:16`
stale count phrasing), alongside prior unharvested carry-over entries. `8B30C0D7`
and `50212CA6` were consumed and archived into `.backlogit/archive/stash.jsonl`
during `243-S` Stage-handback remediation.

## Archived Originals

- `docs/archive/memory/2026-11-16-stage-243-s-option1-operator-pipeline-skills-and-cli-ergonomics.md`
- `docs/archive/memory/2026-11-16-ship-243-s-option1-operator-pipeline-skills-and-cli-ergonomics.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.
