# Conformance Isolation Spike Findings (177-F / 183-S)

Source 7F9CB5E9. Plan `docs/plans/2026-09-18-conformance-isolation-spike-plan.md`
(plan_id conformance-isolation-spike, revision 7). Determined: 2026-10-27 (UTC; local
commit dates read 2026-10-26), on
GitHub-hosted `ubuntu-24.04` runners (image `ubuntu24/20261012.334.1`).

This artifact **transcribes** verdicts observed by the four determining tasks and
reads off the I7 rule from the recorded redirect chain. It determines nothing.
Evidence handling (R6): environment-variable **names** and path presence/absence
only; no value, token, key fragment or credential content appears anywhere.

## Summary

All seven properties are **ACHIEVABLE** and **DETERMINED**. The SAFE_CLOSE unit
does **not** degrade to evidence-and-documentation only.

## Operator-authorized deviation (Option A1)

GitHub returns HTTP 404 for `workflow_dispatch` against a workflow file that does
not exist on the default branch (`main`). The operator explicitly approved
(Option A1) adding a **branch-scoped `push` trigger**
(`push: branches: [feat/183-s-conformance-isolation-spike]`) alongside
`workflow_dispatch` in `.github/workflows/spike-177-isolation-probe.yml`. The
probe is selected from the `workflow_dispatch` input **or** from a
`[probe:<name>]` tag in the head commit message; a push with no tag exits cleanly.
All four probe runs below were executed by `push` events on that branch. The
workflow keeps `permissions: {}` (the runner still mints a `GITHUB_TOKEN`, but with
no scopes beyond metadata read; the I1 inventory shows no token-named variable
reaches a step), receives no explicitly passed secrets and performs no checkout.
The commit message and dispatch input reach the shell only through `env:`
variables, are matched against a fixed allowlist regex, and are never interpolated
into a `run:` script. "Branch-scoped" is a name filter only: anyone with write
access to that branch could trigger it. The workflow file and the four run logs remain
in branch history and in public Actions history; with the required merge-commit
strategy the creation and removal commits enter `main` history (not its tree).
The workflow is removed in the same commit that lands this artifact, so the
deviation never reaches `main`. The plan's `workflow_dispatch`-only constraint was
therefore relaxed for this branch only, with operator approval.

## I1 gate transcription

Observed `docs/spikes/2026-09-18-conformance-isolation-i1-gate.md` carries exactly
one `I1_GATE:` line, token `ACHIEVABLE` (preceded by a one-line `# I1 Gate` heading
that the repository's markdownlint MD041 rule requires; a heading-free single-line
file failed CI, and exempting it would have triggered the code-change test lane):

`I1_GATE: ACHIEVABLE | verdict=DETERMINED | mechanism=env-i-scrub-and-docker-network-none-no-checkout-permissions-empty | checked=2026-10-27`

The gate was OPEN before any gated probe dispatched (gate file commit 38f2120
precedes the I7, I2/I3 and I4-I6 probe commits). Acquisition-boundary disclosure: the
release-asset downloads of runs 40462799836 (I7) and 40463144264 (I2) were made by
`curl` in the raw runner step, not inside the credential-free container. That step
had no token-named variable, no checkout, `permissions: {}`, and the asset was never
executed; but the raw runner home does contain the unread, potentially
credential-bearing `/home/runner/.docker/config.json` (see I1). The I1 verdict
therefore establishes a credential-free boundary for handling and executing untrusted
bytes (container and scrubbed shell), not that the acquiring step itself was
credential-free. Acquisition inside the container boundary is deferred follow-up
`5B65BA9C`.  177.005-T and 177.002-T read it
as their first action; 177.001-T inherited the precedence through 177.005-T.

## Property verdicts

### I1 - no credentials in the job environment: ACHIEVABLE

Run `i1-credentials`, run_id 40462584417
(<https://github.com/softwaresalt/GSD/actions/runs/40462584417>).

- Mechanism: `permissions: {}`, no secrets passed, `actions/checkout` omitted (so no
  credential persistence is possible; the persist-credentials setting is
  not-applicable because checkout is absent), plus execution of untrusted work only
  inside a `docker run --network none` container that mounts nothing. `env -i` is
  environment-variable scrubbing only: it keeps the runner UID and filesystem access, so
  `/home/runner/.docker/config.json` stays reachable by absolute path. `env -i` is
  therefore a complement to, never an alternative to, the filesystem-isolating container.
- Raw runner step environment: variable names present, all runner or toolchain metadata
  (for example `CI`, `GITHUB_*`, `RUNNER_*`, `JAVA_HOME*`, `PATH`). No name matching
  `token|secret|password|passwd|credential|api_key|apikey|auth` was present.
- Raw runner path presence: `~/.git-credentials`, `~/.netrc`, `~/.aws`,
  `~/.config/gcloud`, `~/.azure`, `~/.ssh`, `~/.npmrc`, `~/.config/gh`, `~/.kube`,
  `/home/runner/.credentials`, `/home/runner/.credentials_rsaparams`,
  `/home/runner/runners`, `/opt/runner/.credentials`, `/etc/docker/config.json` and
  `/root/.docker/config.json` ABSENT. `/home/runner/.docker/config.json` was
  PRESENT on the raw runner (presence only; content not read, so it is
  potentially credential-bearing rather than known to be). It is the one path
  with that potential present on the raw runner, so the untrusted work must not
  run in the raw step environment or mount that home directory.
- Git config: `credential.helper` and `http.extraheader` ABSENT at system and global scope.
- Scrubbed `env -i` subshell: names `HOME, PATH, PWD, SHLVL, _`; credential-named count 0.
- `--network none` container: names `HOME, HOSTNAME, PATH, PWD, SHLVL`; credential paths
  (`/root/.git-credentials`, `.netrc`, `.docker/config.json`, `.aws`, `.ssh`,
  `/var/run/secrets`, `/run/secrets`, `/var/run/docker.sock`) all ABSENT.

### I2 - egress denied after acquisition: ACHIEVABLE

Run `i2-i3-egress`, run_id 40463144264
(<https://github.com/softwaresalt/GSD/actions/runs/40463144264>).

- The job first acquired the release asset (`acquired http_code=200`) and confirmed
  host egress worked (`host_control_http_code=200`).
- Mechanism A (`docker run --network none`): only `lo` present;
  `EGRESS_HTTPS=DENIED`, `EGRESS_IP=DENIED`, `DNS=DENIED`.
- Mechanism B (`unshare -n`): `NETNS_EGRESS=DENIED`. The interface listing printed in
  that step came from the unchanged host sysfs mount and is not evidence of namespace
  contents; the denial outcome is the observation.
- Recommended mechanism: `docker --network none`.

### I3 - repository absent or read-only: ACHIEVABLE

Same run, 40463144264.

- Repository omitted: `GITHUB_WORKSPACE_EXISTS=yes entries=0`, `WORKSPACE_GIT=ABSENT`;
  inside the container `/workspace`, `/github`, `/github/workspace`,
  `/home/runner/work`, `/repo`, `/src` ABSENT.
- Read-only write attempt: asset directory mounted `-v ...:ro`, file mode `-r--r--r--`,
  `RO_MOUNT_WRITE=DENIED`.

### I4 - disposable mounts: ACHIEVABLE

Run `i4-i6-containment`, run_id 40463335333
(<https://github.com/softwaresalt/GSD/actions/runs/40463335333>).

- Mount type `tmpfs` (`rw,nosuid,nodev,noexec,size=8192k,mode=700`) on a
  `--read-only` container: `EXEC_ON_NOEXEC_TMPFS=DENIED`, `ROOTFS_WRITE=DENIED`.
- State written to the tmpfs did not survive: after container exit the host showed
  the path ABSENT and `docker ps -aq` reported 0 containers.

### I5 - TOCTOU-resistant handle: ACHIEVABLE

Same run, 40463335333.

- File opened `O_RDONLY | O_CLOEXEC | O_NOFOLLOW`; SHA-256 verified through the open
  descriptor (`I5_VERIFIED_VIA_FD=True`).
- The path was then replaced by a different binary (`I5_PATH_NOW_DIFFERENT=True`).
- Execution through the verified descriptor ran the original bytes
  (`I5_EXECUTED_VERIFIED_HANDLE`, exit 0) while execution by path ran the substitute
  (contrast exit 1). Descriptor is close-on-exec.
- Mechanism: execute via `fexecve`/`execve(fd)` on the verified descriptor, never by path.
  Scope: the property as defined is resistance to path substitution between verify and
  execute, and that is what was observed (rename replaces the path with a different
  inode). Byte-immutability of the verified inode against a same-UID in-place write
  was NOT probed and is not claimed: `O_RDONLY` and a 0700 directory do not prevent
  it. A sealing mechanism (for example a sealed `memfd` copy made before verification)
  is untested and recorded as deferred follow-up `A5D05CAC`. Descriptor execution suits native
  binaries, not scripts.

### I6 - hardlink and symlink substitution resistance: ACHIEVABLE

Same run, 40463335333. Execution context: the I5 and I6 Python probes ran on the runner
host (as the unprivileged runner user, after the `--network none` container of I4
exited), not inside that container. They exercise kernel filesystem semantics
(`O_EXCL`, `O_NOFOLLOW`, `execve(fd)`), but their outcome inside the credential-free,
network-denied sandbox was not separately observed; re-running them there is deferred
follow-up `E03C7881`.

- Directory mode `0700`; `fs.protected_symlinks=1`, `fs.protected_hardlinks=1`.
- Pre-planted symlink: `O_CREAT|O_EXCL|O_NOFOLLOW` refused `EEXIST`; open with
  `O_NOFOLLOW` refused `ELOOP`; decoy unchanged.
- Pre-planted hardlink: `O_CREAT|O_EXCL` refused `EEXIST`; decoy unchanged.
- Another local user (`nobody`) could not plant into the directory (`DENIED`). The
  `protected_symlinks` applies to sticky world-writable directories, while
  `protected_hardlinks` is enforced by file ownership and access checks and also
  applies in ordinary directories; in this 0700 directory the symlink sysctl is not
  the operative control (the mode and `O_EXCL|O_NOFOLLOW` are), and the hardlink
  sysctl remains a defense in depth.
- Clean exclusive creation succeeded.

### I7 - redirect rule derived from observed acquisition: ACHIEVABLE

Run `i7-acquisition`, run_id 40462799836
(<https://github.com/softwaresalt/GSD/actions/runs/40462799836>).

Observed chain (verbatim, hosts only; query strings never printed), request
`https://github.com/softwaresalt/backlogit/releases/download/v1.11.0/backlogit-linux-amd64`:

1. hop 1: host `github.com`, status `302`, redirects to host `release-assets.githubusercontent.com`
2. hop 2: host `release-assets.githubusercontent.com`, status `200` (terminal host)

Download (GET): `final_http_code=200 num_redirects=1 size_download=17531172`; the GET
log records only the final status, redirect count and size, not per-hop hosts, so
the per-hop chain above comes from the `curl -I` header trace alone. The GET's
`num_redirects=1` is consistent with that chain but does not independently
establish its hosts. Computed
SHA-256 equalled the published SHA-256 (`d77d9028...dffd4`); asset not executed.

Redirect rule read off: allow HTTPS only; first hop must be `github.com`; permit
exactly one `302` to `release-assets.githubusercontent.com` (terminal, `200`);
reject any other host, any scheme downgrade, and more than one redirect; verify the
SHA-256 against the published `SHA256SUMS` before use.

Limitation disclosed: this is a single-observation rule for one asset on one date.
The per-hop chain was observed by one header trace; the GET download is only
consistent with it (one redirect), and no second job run repeated it. The rule's
CDN host should be re-probed, with per-hop GET evidence, before it is hard-coded
(deferred follow-up `16E0FDC9`). The expected
SHA-256 came from `SHA256SUMS` on the same release host, so it is not an
independent source from the asset.

## Coverage Ledger

| Property | Determining task | Verdict | Evidence location | State |
|---|---|---|---|---|
| I1 | 177.004-T | ACHIEVABLE | Section I1 (inventory, mechanism) and I1 gate transcription | DETERMINED |
| I2 | 177.001-T | ACHIEVABLE | Section I2 (post-acquisition egress attempt, mechanism) | DETERMINED |
| I3 | 177.001-T | ACHIEVABLE | Section I3 (repository omitted, read-only write attempt) | DETERMINED |
| I4 | 177.002-T | ACHIEVABLE | Section I4 (tmpfs, disposal observed) | DETERMINED |
| I5 | 177.002-T | ACHIEVABLE | Section I5 (substitution attempt, outcome) | DETERMINED |
| I6 | 177.002-T | ACHIEVABLE | Section I6 (hardlink and symlink attempts, outcome) | DETERMINED |
| I7 | 177.005-T observes; 177.003-T transcribes | ACHIEVABLE | Section I7 (redirect chain, rule) | DETERMINED |

## Advisory note (K6, P3, review 5E45691A)

`I2` was observed in a separate job dispatch (`i2-i3-egress`, run 40463144264) from
177.005-T's acquisition job (run 40462799836), so 177.001-T touches nothing
untrusted from 177.005-T: it performs its own acquisition inside its own job and
never consumes an artifact produced by another job. The I2 observation is
therefore in-job post-acquisition, and the 177.005-T job is not reused.

## Cleanup Evidence

In the block below, `CLEANUP_DISPATCH` is the plan-mandated label; all four runs
were push-triggered (event `push`), not `workflow_dispatch`, per the Option A1
deviation above. The I1 gate file (commit 38f2120) precedes every gated probe
commit (efdd3a8, 646a8ca, 1b6f5c3). Review 5E45691A is a stash entry ID.

CLEANUP_WORKFLOW_PATH: .github/workflows/spike-177-isolation-probe.yml
CLEANUP_CREATED_COMMIT: 7a9298d8776115d245aff847337e5d10491c02ba
CLEANUP_DISPATCH: i1-credentials | run_id=40462584417 | url=https://github.com/softwaresalt/GSD/actions/runs/40462584417
CLEANUP_DISPATCH: i7-acquisition | run_id=40462799836 | url=https://github.com/softwaresalt/GSD/actions/runs/40462799836
CLEANUP_DISPATCH: i2-i3-egress | run_id=40463144264 | url=https://github.com/softwaresalt/GSD/actions/runs/40463144264
CLEANUP_DISPATCH: i4-i6-containment | run_id=40463335333 | url=https://github.com/softwaresalt/GSD/actions/runs/40463335333
CLEANUP_REMOVED_COMMIT: 69468593b24eed605fbb100224310907b06eec3b
CLEANUP_TIP_OBSERVATION: WORKFLOW_ABSENT | observed_tip=69468593b24eed605fbb100224310907b06eec3b | path_clean_at_observation=yes | observed_at=2026-10-27

## Composed State

COMPOSED_STATE: ISOLATION_CHARACTERIZED | determined=7 | floor_invoked=0 | absent=0 | cleanup=PROVEN | checked=2026-10-27