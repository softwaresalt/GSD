package preprci

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	// wslScratchParent is the only guest location the WSL runner writes outside
	// the mounted workspace. Each run owns one directory below it and removes it.
	wslScratchParent = "/tmp"
	wslScratchPrefix = "gsd-ci-"
	wslRunMarker     = "GSD_GUEST_RUN"
	wslSystemPath    = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	gsdModuleLine    = "module github.com/softwaresalt/GSD"
	fixtureRel       = ".gsd/runtime/tmp/published-backlogit"
)

var (
	guestHostOS = runtime.GOOS
	wslHostPath = windowsPathToWSL
)

// wslQualifyScript only reads guest state. Its argument is the workspace path.
const wslQualifyScript = `
printf 'os=%s\n' "$(uname -s)"
[ -d "$1" ] && echo workspace=ok
go=
for c in "$(command -v go 2>/dev/null)" /usr/local/go/bin/go "$HOME/sdk/go/bin/go"; do
  case $c in ''|/mnt/*) continue ;; esac
  if [ -x "$c" ]; then go=$c; break; fi
done
printf 'go=%s\n' "$go"
[ -z "$go" ] || printf 'goversion=%s\n' "$(XDG_CONFIG_HOME=/dev/null GOENV=off GOTOOLCHAIN=local "$go" env GOVERSION 2>/dev/null)"
cc=
for c in gcc clang; do
  p=$(command -v "$c" 2>/dev/null) || continue
  case $p in /mnt/*) continue ;; esac
  cc=$p; break
done
printf 'cc=%s\n' "$cc"
if [ -n "$cc" ] && printf '#include <stdlib.h>\n#include <pthread.h>\n' | "$cc" -E -x c - >/dev/null 2>&1; then
  echo headers=ok
fi
git=$(command -v git 2>/dev/null)
case $git in /mnt/*) git= ;; esac
printf 'git=%s\n' "$git"
`

// wslMaterializeScript claims the first free scratch slot for this run and
// checks the bundled candidate snapshot out there, printing the slot. Slot
// paths are stable across runs so that Go's build cache, which is keyed on the
// source directory, can be reused. The claim is a link beside the slot whose
// target is the run's identity: creating it is one atomic step, so cleanup can
// find the slot however early setup is interrupted. The slot's bin holds only
// the qualified git, so execution can put it first on PATH.
// Arguments: prefix nonce bundle head fixture legacy-fixture git.
const wslMaterializeScript = `
set -eu
slot=0
while :; do
  dir=$1-$slot
  if ln -sn "$2" "$dir.owner" 2>/dev/null; then
    mkdir -m 700 "$dir" 2>/dev/null && break
    rm -f -- "$dir.owner"
  fi
  slot=$((slot + 1))
  if [ "$slot" -ge 16 ]; then
    echo "no free scratch directory among $1-0 to $1-15" >&2
    exit 68
  fi
done
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
repo=$dir/repo
git init -q -b main "$repo"
git -C "$repo" config user.email preprci@localhost
git -C "$repo" config user.name 'GSD Pre-PR CI'
git -C "$repo" fetch -q "$3" refs/heads/main
git -C "$repo" reset -q --hard FETCH_HEAD
if [ "$(git -C "$repo" rev-parse HEAD)" != "$4" ]; then
  echo "guest checkout does not match candidate snapshot $4" >&2
  exit 67
fi
mkdir -p "$repo/.gsd/runtime/tmp/home"
mkdir "$dir/bin"
# Link a native git, because product code refuses to run "#!" files. A git that
# is already a script gets a wrapper, so it can still find files from $0.
if [ "$(head -c 2 "$7")" = '#!' ]; then
  quoted=$(printf '%s' "$7" | sed "s/'/'\\\\''/g")
  printf '#!/bin/sh\nexec '\''%s'\'' "$@"\n' "$quoted" >"$dir/bin/git"
  chmod 755 "$dir/bin/git"
else
  ln -s "$7" "$dir/bin/git"
fi
if [ -n "$5" ]; then
  mkdir "$dir/fixtures"
  cp "$5" "$dir/fixtures/backlogit"
  cp "$6" "$dir/fixtures/backlogit-legacy"
  chmod 755 "$dir/fixtures/backlogit"
fi
printf '%s\n' "$dir"
`

// wslReapScript kills and waits out every guest process that belongs to one run,
// then removes the scratch slot that run owns, if it claimed one.
// Arguments: prefix nonce parent.
const wslReapScript = `
prefix=$1 nonce=$2
case $prefix in
  "$3"/gsd-ci-*) ;;
  *) echo "refusing to clean unexpected path $prefix" >&2; exit 64 ;;
esac
[ -n "$nonce" ] || { echo "refusing to clean without a run identity" >&2; exit 64; }
dir=
# Setup may still be claiming a slot while cleanup starts, so look every pass.
claimed() {
  for lock in "$prefix"-*.owner; do
    if [ "$(readlink "$lock" 2>/dev/null)" = "$nonce" ]; then
      dir=${lock%.owner}
    fi
  done
}
owned() {
  for p in /proc/[0-9]*; do
    pid=${p#/proc/}
    [ "$pid" = "$$" ] && continue
    if tr '\0' '\n' 2>/dev/null <"$p/environ" | grep -qx "GSD_GUEST_RUN=$nonce"; then
      echo "$pid"
      continue
    fi
    [ -n "$dir" ] || continue
    for link in cwd exe; do
      target=$(readlink "$p/$link" 2>/dev/null) || continue
      case $target in "$dir"|"$dir"/*) echo "$pid"; break ;; esac
    done
  done
}
signal=TERM
tries=0
while claimed; pids=$(owned); [ -n "$pids" ]; do
  [ "$tries" -ge 10 ] && signal=KILL
  if [ "$tries" -ge 50 ]; then
    echo "guest processes survived cleanup:" $pids >&2
    exit 66
  fi
  kill -s "$signal" $pids 2>/dev/null
  tries=$((tries + 1))
  sleep 0.2
done
claimed
[ -n "$dir" ] || exit 0
chmod -R u+w "$dir" 2>/dev/null
rm -rf -- "$dir" && rm -f -- "$dir.owner"
`

type wslToolchain struct {
	Go        string
	GoVersion string
	CC        string
	Git       string
	// Fixture paths are guest views of published Linux test engines, when present.
	Fixture       string
	LegacyFixture string
	fixtureFiles  []string
}

type wslLinuxGuestRunner struct {
	executable string
	distro     string
	hostRoot   string
	toolchain  *wslToolchain
}

func (r wslLinuxGuestRunner) describe() string {
	if r.distro == "" {
		return "default WSL distribution"
	}
	return fmt.Sprintf("WSL distribution %q", r.distro)
}

func (r wslLinuxGuestRunner) command(args ...string) []string {
	argv := []string{r.executable}
	if r.distro != "" {
		argv = append(argv, "--distribution", r.distro)
	}
	return append(argv, args...)
}

func (r wslLinuxGuestRunner) spec(argv []string) procexec.ExecSpec {
	return procexec.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		// WSL_UTF8 keeps wsl.exe's own diagnostics readable.
		Env: append(ChildEnvironment(r.hostRoot), "WSL_UTF8=1"), WorkspaceRoot: r.hostRoot,
	}
}

func (r wslLinuxGuestRunner) script(ctx context.Context, script string, args ...string) (procexec.ExecResult, error) {
	return r.scriptWithEnv(ctx, nil, script, args...)
}

func (r wslLinuxGuestRunner) scriptWithEnv(ctx context.Context, env []string, script string, args ...string) (procexec.ExecResult, error) {
	argv := r.command("--cd", "/", "--exec")
	if len(env) > 0 {
		argv = append(append(argv, "env"), env...)
	}
	argv = append(argv, "sh", "-c", script, "gsd-wsl")
	return execGuestFixedArgv(ctx, r.spec(append(argv, args...)))
}

// wslStepError reports a runner failure. It deliberately avoids the ": exit N"
// form that classifies a lane as an executed test failure.
func wslStepError(action string, result procexec.ExecResult, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	detail := strings.TrimSpace(RedactOutput(append(append([]byte(nil), result.Stderr...), result.Stdout...)))
	return fmt.Errorf("%s failed (status %d): %s", action, result.ExitCode, detail)
}

// qualify verifies everything race-enabled verification needs without changing
// the guest. Every failure is actionable and none selects another backend.
func (r wslLinuxGuestRunner) qualify(ctx context.Context) (wslToolchain, error) {
	workspace, err := wslHostPath(r.hostRoot)
	if err != nil {
		return wslToolchain{}, err
	}
	result, err := r.script(ctx, wslQualifyScript, workspace)
	if err != nil || result.ExitCode != 0 {
		return wslToolchain{}, wslStepError(r.describe()+" availability check", result, err)
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(result.Stdout), "\n") {
		if key, value, ok := strings.Cut(strings.TrimRight(line, "\r"), "="); ok {
			values[key] = value
		}
	}
	tc := wslToolchain{Go: values["go"], GoVersion: values["goversion"], CC: values["cc"], Git: values["git"]}
	var missing []string
	if values["os"] != "Linux" {
		missing = append(missing, "guest does not report a Linux kernel")
	}
	if values["workspace"] != "ok" {
		missing = append(missing, fmt.Sprintf("workspace is not visible at %s (check the automount settings in /etc/wsl.conf)", workspace))
	}
	switch {
	case tc.Go == "":
		missing = append(missing, "Go toolchain not found on PATH, in /usr/local/go/bin or in $HOME/sdk/go/bin")
	case tc.GoVersion == "":
		missing = append(missing, "Go at "+tc.Go+" did not report a version")
	}
	switch {
	case tc.CC == "":
		missing = append(missing, "C compiler not found, which go test -race requires (Debian/Ubuntu: sudo apt-get install -y gcc libc6-dev)")
	case values["headers"] != "ok":
		missing = append(missing, "C library headers are missing, which go test -race requires (Debian/Ubuntu: sudo apt-get install -y libc6-dev)")
	}
	if tc.Git == "" {
		missing = append(missing, "git not found")
	}
	if err := r.locateFixtures(&tc); err != nil {
		missing = append(missing, err.Error())
	}
	if len(missing) > 0 {
		return wslToolchain{}, fmt.Errorf("%s is not ready for Linux verification: %s", r.describe(), strings.Join(missing, "; "))
	}
	return tc, nil
}

// locateFixtures finds the published Linux Backlogit engines at the location the
// hosted CI job installs them. GSD's own suite requires them; other workspaces
// have none.
func (r wslLinuxGuestRunner) locateFixtures(tc *wslToolchain) error {
	var files, guest []string
	for _, name := range []string{"backlogit", "backlogit-legacy"} {
		resolved, err := safefs.ResolveContainedPath(r.hostRoot, filepath.Join(filepath.FromSlash(fixtureRel), name))
		if err != nil {
			return fmt.Errorf("contain Linux test fixture %s: %w", name, err)
		}
		info, err := os.Lstat(resolved)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
			break
		}
		if err != nil {
			return fmt.Errorf("inspect Linux test fixture %s: %w", name, err)
		}
		guestPath, err := wslHostPath(resolved)
		if err != nil {
			return err
		}
		files, guest = append(files, resolved), append(guest, guestPath)
	}
	if len(files) == 2 {
		tc.Fixture, tc.LegacyFixture, tc.fixtureFiles = guest[0], guest[1], files
		return nil
	}
	module, err := os.ReadFile(filepath.Join(r.hostRoot, "go.mod"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read go.mod: %w", err)
	}
	for _, line := range strings.Split(string(module), "\n") {
		if strings.TrimSpace(line) == gsdModuleLine {
			return fmt.Errorf("published Linux Backlogit fixtures are missing: place the checksum-verified backlogit and backlogit-legacy assets listed in .github/workflows/ci.yml under %s", fixtureRel)
		}
	}
	return nil
}

// containedSnapshot accepts only the immutable candidate snapshots created by
// CreateContainedSnapshot, so a live checkout never enters the guest.
func (r wslLinuxGuestRunner) containedSnapshot(root string) (string, error) {
	resolved, err := safefs.ResolveContainedPath(r.hostRoot, root)
	if err != nil {
		return "", fmt.Errorf("WSL guest requires a contained candidate snapshot: %w", err)
	}
	tmp, err := safefs.ResolveContainedPath(r.hostRoot, filepath.Join(".gsd", "runtime", "tmp"))
	if err != nil {
		return "", fmt.Errorf("contain runtime tmp: %w", err)
	}
	parent, parentErr := os.Stat(filepath.Dir(resolved))
	want, wantErr := os.Stat(tmp)
	if parentErr != nil || wantErr != nil || !os.SameFile(parent, want) ||
		!strings.HasPrefix(filepath.Base(resolved), "gsd-ci-check-") {
		return "", fmt.Errorf("WSL guest requires a contained candidate snapshot, refusing %s", root)
	}
	return resolved, nil
}

// bundleSnapshot packs the snapshot commit, including file modes, into one file.
func (r wslLinuxGuestRunner) bundleSnapshot(ctx context.Context, snapshot, nonce string) (head, bundle string, err error) {
	bundle = filepath.Join(filepath.Dir(snapshot), filepath.Base(snapshot)+"."+nonce+".bundle")
	var output []byte
	for _, argv := range [][]string{
		{"git", "rev-parse", "--verify", "HEAD"},
		{"git", "bundle", "create", bundle, "HEAD", "refs/heads/main"},
	} {
		result, err := execGuestFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: snapshot,
			Env: gates.SanitizedGitEnv(), WorkspaceRoot: snapshot,
		})
		if err != nil || result.ExitCode != 0 {
			return "", bundle, wslStepError("bundle candidate snapshot", result, err)
		}
		if output == nil {
			output = result.Stdout
		}
	}
	return strings.TrimSpace(string(output)), bundle, nil
}

func (r wslLinuxGuestRunner) release(prefix, nonce string) error {
	var cleanupErr error
	runGuestCleanup(func(ctx context.Context) {
		result, err := r.script(ctx, wslReapScript, prefix, nonce, wslScratchParent)
		if err != nil || result.ExitCode != 0 {
			cleanupErr = wslStepError("clean up WSL run "+nonce+" under "+prefix, result, err)
		}
	})
	return cleanupErr
}

// Exec runs one command against a fresh guest copy of the candidate snapshot.
// Guest processes are reaped before it returns, including after cancellation,
// because ending wsl.exe does not end what it started.
func (r wslLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (result procexec.ExecResult, err error) {
	root, err := canonicalGuestSpecRoot(spec)
	if err != nil {
		return result, err
	}
	snapshot, err := r.containedSnapshot(root)
	if err != nil {
		return result, err
	}
	dir, err := safefs.ResolveContainedPath(root, spec.Dir)
	if err != nil {
		return result, err
	}
	rel, err := filepath.Rel(snapshot, dir)
	if err != nil {
		return result, err
	}
	toolchain := r.toolchain
	if toolchain == nil {
		qualified, err := r.qualify(ctx)
		if err != nil {
			return result, err
		}
		toolchain = &qualified
	}
	cacheRoot, err := prepareWSLGuestCacheRoot(r.hostRoot)
	if err != nil {
		return result, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return result, fmt.Errorf("name WSL run: %w", err)
	}
	nonce := hex.EncodeToString(random[:])
	head, bundle, err := r.bundleSnapshot(ctx, snapshot, nonce)
	defer func() {
		if removeErr := os.Remove(bundle); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove snapshot bundle: %w", removeErr))
		}
	}()
	if err != nil {
		return result, err
	}
	guestBundle, err := wslHostPath(bundle)
	if err != nil {
		return result, err
	}
	prefix := path.Join(wslScratchParent, wslScratchPrefix+guestPathID(r.hostRoot))
	defer func() { err = errors.Join(err, r.release(prefix, nonce)) }()
	setup, setupErr := r.scriptWithEnv(ctx, []string{wslRunMarker + "=" + nonce}, wslMaterializeScript,
		prefix, nonce, guestBundle, head, toolchain.Fixture, toolchain.LegacyFixture, toolchain.Git)
	if setupErr != nil || setup.ExitCode != 0 {
		return result, wslStepError("prepare WSL snapshot", setup, setupErr)
	}
	scratch := strings.TrimSpace(string(setup.Stdout))
	if !strings.HasPrefix(scratch, prefix+"-") {
		return result, fmt.Errorf("prepare WSL snapshot reported an unexpected directory %q", scratch)
	}
	repo := path.Join(scratch, "repo")
	argv := r.command("--cd", path.Join(repo, filepath.ToSlash(rel)), "--exec", "env", "-i")
	argv = append(argv, containedWSLGuestEnvironment(cacheRoot, repo, spec.Env)...)
	argv = append(argv,
		"PATH="+path.Join(scratch, "bin")+":"+path.Dir(toolchain.Go)+":"+wslSystemPath,
		"CC="+toolchain.CC,
		"LANG=C.UTF-8",
		wslRunMarker+"="+nonce,
	)
	if toolchain.Fixture != "" {
		argv = append(argv,
			"GSD_TEST_BACKLOGIT="+path.Join(scratch, "fixtures", "backlogit"),
			"GSD_TEST_BACKLOGIT_LEGACY="+path.Join(scratch, "fixtures", "backlogit-legacy"),
			"GSD_REQUIRE_PUBLISHED_BACKLOGIT=true",
		)
	}
	return execGuestFixedArgv(ctx, r.spec(append(argv, spec.Argv...)))
}

func (r wslLinuxGuestRunner) LinuxGoEnvironment(ctx context.Context, workspace string) (GoGuestEnvironment, error) {
	return linuxGoEnvironmentFromRunner(ctx, workspace, r)
}

// fingerprint covers the distribution and the toolchain execution will use.
func (r wslLinuxGuestRunner) fingerprint(ctx context.Context, workspace string, digest hash.Hash) error {
	toolchain, err := r.qualify(ctx)
	if err != nil {
		return err
	}
	appendGuestFingerprintValue(digest, "kind", []byte("wsl"))
	appendGuestFingerprintValue(digest, "executable", []byte(fingerprintGuestExecutable(r.executable)))
	appendGuestFingerprintValue(digest, "configured-distro", []byte(r.distro))
	appendGuestFingerprintValue(digest, "toolchain", []byte(strings.Join(
		[]string{toolchain.Go, toolchain.GoVersion, toolchain.CC, toolchain.Git}, "\x00")))
	for _, file := range toolchain.fixtureFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("fingerprint Linux test fixture: %w", err)
		}
		sum := sha256.Sum256(content)
		appendGuestFingerprintValue(digest, "fixture", sum[:])
	}
	goEnv := []string{"env", "XDG_CONFIG_HOME=/dev/null", "GOENV=off", toolchain.Go}
	for _, probe := range []struct {
		label string
		argv  []string
	}{
		{"wsl-version", []string{r.executable, "--version"}},
		{"wsl-distro", r.command("--exec", "cat", "/etc/os-release")},
		{"wsl-machine", r.command("--exec", "uname", "-a")},
		{"wsl-go-version", r.command(append(append([]string{"--exec"}, goEnv...), "version")...)},
		{"wsl-go-env", r.command(append(append([]string{"--exec"}, goEnv...),
			"env", "GOOS", "GOARCH", "GOVERSION", "GOROOT", "GOTOOLDIR", "GOTOOLCHAIN", "CGO_ENABLED",
			"GOFLAGS", "GOEXPERIMENT", "GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64",
			"GOPPC64", "GORISCV64", "GOWASM")...)},
		{"wsl-cc-version", r.command("--exec", toolchain.CC, "--version")},
		{"wsl-git-version", r.command("--exec", toolchain.Git, "--version")},
	} {
		if err := fingerprintGuestArgvProbe(ctx, digest, workspace, probe.label, probe.argv); err != nil {
			return err
		}
	}
	return nil
}

// LinuxGuestBackend names the selected facility for diagnostics and receipts.
func LinuxGuestBackend(guest GuestRunner) string {
	switch runner := guest.(type) {
	case nativeLinuxGuestRunner, *nativeLinuxGuestRunner:
		return "native"
	case wslLinuxGuestRunner:
		if runner.distro == "" {
			return "wsl"
		}
		return "wsl:" + runner.distro
	case *wslLinuxGuestRunner:
		return LinuxGuestBackend(*runner)
	case *dockerLinuxGuestRunner:
		return "docker:" + runner.image
	case dockerLinuxGuestRunner:
		return "docker:" + runner.image
	default:
		return ""
	}
}

// resolveConfiguredWSLGuest selects the configured distribution or fails. It
// never consults Docker.
func resolveConfiguredWSLGuest(ctx context.Context, workspace, distro string) (GuestRunner, error) {
	var failures []error
	for _, executable := range []string{"wsl.exe", "wsl"} {
		runner := wslLinuxGuestRunner{executable: executable, distro: distro, hostRoot: workspace}
		toolchain, err := runner.qualify(ctx)
		if err == nil {
			runner.toolchain = &toolchain
			return runner, nil
		}
		failures = append(failures, err)
		// A second launcher name only helps when the first could not start.
		if !errors.Is(err, exec.ErrNotFound) {
			break
		}
	}
	return nil, fmt.Errorf("configured wsl_distro requires WSL and never falls back to Docker: %w", errors.Join(failures...))
}
