# Cascade close: archive-resident `done` members are not yet archived

**Date**: 2026-10-25 | **Shipment**: 196-S / 190-F

## Problem

`gsd shipment cascade-close` exited `5` (`POSTCONDITION_MEMBER_MUTATED`) on task members.

## Cause

`backlogit move <task> --status done` relocates the file to `.backlogit/archive/` with `status: done` and `archived_status: null`. Per the shipment-reconcile Member-Class Status Contract (R-1), only `status: archived` counts as truly archived. The cascade later rewrites those records to `status: archived, archived_status: done`. `compareMemberSnapshots` tolerated that rewrite only for feature (`-F`) members.

## Solution

Tolerate the rewrite for any member whose pre-state `status` is not `archived`, with body hash and `parent_id` unchanged and a terminal post-state. A member that was already `status: archived` before the cascade must stay byte-identical. Covered by `TestCompareMemberSnapshotsArchiveResidentDoneTask`.

## Operational note

Before resetting a failed closure, check `git status` for staged renames. A plain `git commit` includes anything staged; commit the intended paths explicitly.
