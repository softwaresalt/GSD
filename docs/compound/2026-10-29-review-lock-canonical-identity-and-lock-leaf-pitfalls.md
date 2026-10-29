---
title: "OS-released lock files: derive the leaf from the canonical identity, bound it to the workspace, and test the Unix path from Windows"
source: docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md
doc_type: learning
---

# OS-released lock files: derive the leaf from the canonical identity, bound it to the workspace, and test the Unix path from Windows

**Date**: 2026-10-29
**Context**: Shipment `224-S` / feature `217-F` (`internal/ops` review recorder lock, hold-scan fail-closed, bounded bundle reads), local review and Copilot rounds on PR #52.

## Lessons

* **Derive the lock leaf from the canonical manifest, then bound it.** A lock path built as
  `Dir(manifestAbs)/.<base>.review.lock` escapes the workspace when the manifest resolves to the root itself
  (`manifest_path: "."` or `docs/..`): `Dir(root)` is outside. Reject `mRel == "."` and any canonical manifest directory
  that is not lexically inside the real root before any `MkdirAll`, `Lstat` or open. Check containment of the directory
  that is actually used, not of `path.Dir(mRel)`.
* **Never dereference the lock leaf.** Do not pass the lock path through `EvalSymlinks` or containment resolution, refuse
  symlink and non-regular leaves with `Lstat` before opening, and open without following (`O_NOFOLLOW` on Unix,
  `FILE_FLAG_OPEN_REPARSE_POINT` and no `FILE_FLAG_DELETE_ON_CLOSE` on Windows). A hard link still passes those checks, so
  reject a link count above one or stop writing metadata into the lock file (open follow-up: stash `03D7E481`).
* **Kernel locks beat marker files for crash liveness.** `flock(LOCK_EX|LOCK_NB)` on Unix and `CreateFile` with share mode 0
  on Windows are released by the kernel when the holder dies, so a killed recorder never leaves a stale lock. Unlink under
  `LOCK_EX` and re-verify inode identity (`os.SameFile`) after acquiring, because a prior holder may have unlinked the inode.
* **Directory durability is a chain.** Each fsync fix exposes the next link: the intent parent, rollback directories, then
  the parent of every newly created directory (open follow-up: stash `A0FBAC76`). State the durability contract explicitly in the
  plan so review rounds converge.
* **Test the Unix lock from a Windows host.** `go test -c` with `GOOS=linux` produces a static test binary that runs under
  WSL from a TempDir on ext4 (`/tmp`); run it for the lock and flock tests. Binaries that need `go` or baked Windows paths
  will fail for unrelated reasons, so run only the packages and tests the change touches.
* **Process**: a hosted Copilot round on a new HEAD takes about 10 minutes and re-arms on every push, so batch fixes and push
  once. Reply with the deferred stash ID and resolve a thread only after capture exists (P-021 C2).
* **Process**: `backlogit move <task> done` with a commit SHA (MCP) relocates the record to `archive/` with `status: done`;
  shipment-reconcile classifies by declared status, so these members are `matched`, and the cascade rewrites them to `archived`.
