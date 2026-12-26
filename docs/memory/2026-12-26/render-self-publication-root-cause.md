---
type: session-checkpoint
date: "2026-12-26"
created_at: "2026-12-26T01:29:42Z"
branch: "fix/launcher-directory-write-guards"
status: "live-recovered-awaiting-review"
---

# Render-self publication failure: root cause and fix

## Cause

`start.ps1` opened each ancestor of the workspace, the workspace root, `.gsd`,
`.gsd\runtime`, `.gsd\runtime\tmp`, `.bin` and `.bin\bun-cache` with share mode
`FILE_SHARE_READ` and kept those handles for the life of its PowerShell process.
A rename into a directory needs write access to that directory, so every atomic
publication into them failed with `ERROR_SHARING_VIOLATION`. `.github` is not
held, which is why the Markdown outputs published while the manifest and bundle
did not. Commit `fce1cb7` added the write-denying handle; the earlier design
asked only for handles that deny delete.

The handle is on the directory, not the destination file, so file-level holder
probes reported nothing. A handle on the destination file itself produces
"Access is denied" instead, which rules out ordinary readers, MCP servers and
antivirus for these failures.

## Evidence

* A directory handle with that share mode reproduces the recorded message for
  the manifest and the ZIP in a disposable copy of the repository.
* On the live workspace, the only holder of `.bin` and `.gsd` was the shell that
  launched the agent session.
* The one successful write after the merge (20:28Z) preceded that launcher run.
* The original failures on 2026-12-24 match this signature. Which process held
  the handles then was not recorded, so that link is inferred.

## Fix

The launcher and its template now close the write-denying guards once the
runtime directories are created and verified. The delete-denying pins still last
for the Copilot process. No renderer or `safefs` code changed.

Narrowed protection: after startup, another process may open these directories
for writing. That permits converting an empty directory into a junction in
place. NTFS refuses this for a non-empty directory (error 145, verified), which
covers the workspace root and its ancestors.

## Verification

* `TestStartupLauncherAllowsPublicationWhileAgentRuns` failed for both launchers
  before the fix (all seven directories blocked) and passes after it.
* `go test ./internal/startupscript` passes. `go build ./...`, `go vet`,
  `gofmt` and `golangci-lint --new-from-rev main` are clean.
* Real launcher with a stub agent in a disposable copy:

  | Step | Before (`9e055a3`) | After (`18f04cb`) |
  |---|---|---|
  | First render | exit 2, ZIP "being used by another process" | exit 0, ZIP and manifest |
  | Second render | exit 2 | exit 0, no changes |
  | `render-self --check` | drift | exit 0 |
  | `verify-workspace` | PASS | PASS |

* A template edit in the copy made `--check` report the Markdown, ZIP and
  manifest.

## Live recovery

The recovery render ran outside the agent session. Its own output was not
captured. Checked afterwards on the fix branch:

* `.bin\gsd.exe render-self --workspace . --check`: PASS, 0 changed paths.
* `.bin\gsd.exe verify-workspace`: PASS, 0 blockers, 0 warnings.
* `.bin\gsd-assets.zip` was rewritten at `2026-12-26T03:46:52Z`.
* The only manifest change is the `start.ps1` checksum, which matches the file.
* A rename inside `.gsd` succeeded, so no old launcher was holding its guards.

## Rollback

Revert `18f04cb`, restart the launcher, and render again. There is no data or
schema change.

## Not covered

* Workspaces already installed from `start.ps1.tmpl` keep the defect until their
  launcher is updated.
* `render-self` still publishes one file at a time, so a later failure leaves
  earlier files written. It lists what it wrote.
* Linux was checked by cross-compiling only; hosted CI has not run.
