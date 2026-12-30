package preprci

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
)

// fakeWSL answers the WSL runner's probes without a WSL installation.
type fakeWSL struct {
	t          *testing.T
	qualify    map[string]string
	calls      []procexec.ExecSpec
	runResult  procexec.ExecResult
	runErr     error
	setupErr   error
	onRun      func()
	reapStatus int
	reapCtxErr []error
	toolOutput string
}

func newFakeWSL(t *testing.T) *fakeWSL {
	t.Helper()
	originalExec, originalPath, originalOS := execGuestFixedArgv, wslHostPath, guestHostOS
	t.Cleanup(func() {
		execGuestFixedArgv, wslHostPath, guestHostOS = originalExec, originalPath, originalOS
	})
	guestHostOS = "windows"
	wslHostPath = func(value string) (string, error) {
		abs, err := filepath.Abs(value)
		if err != nil {
			return "", err
		}
		return "/mnt/c" + filepath.ToSlash(strings.TrimPrefix(abs, filepath.VolumeName(abs))), nil
	}
	fake := &fakeWSL{t: t, qualify: map[string]string{
		"os": "Linux", "workspace": "ok", "go": "/home/dev/sdk/go/bin/go",
		"goversion": "go1.24.13", "cc": "/usr/bin/gcc", "headers": "ok", "git": "/usr/bin/git",
	}}
	execGuestFixedArgv = fake.exec
	return fake
}

func (f *fakeWSL) exec(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
	f.calls = append(f.calls, spec)
	argv := strings.Join(spec.Argv, "\x00")
	switch {
	case spec.Argv[0] == "git":
		if slices.Contains(spec.Argv, "rev-parse") {
			return procexec.ExecResult{Stdout: []byte(strings.Repeat("a", 40) + "\n")}, nil
		}
		return procexec.ExecResult{}, nil
	case strings.Contains(argv, wslQualifyScript):
		var out strings.Builder
		for key, value := range f.qualify {
			out.WriteString(key + "=" + value + "\n")
		}
		return procexec.ExecResult{Stdout: []byte(out.String())}, nil
	case strings.Contains(argv, wslMaterializeScript):
		// The script reports the free slot it claimed.
		prefix := spec.Argv[slices.Index(spec.Argv, wslMaterializeScript)+2]
		return procexec.ExecResult{Stdout: []byte(prefix + "-0\n")}, f.setupErr
	case strings.Contains(argv, wslReapScript):
		f.reapCtxErr = append(f.reapCtxErr, ctx.Err())
		if _, ok := ctx.Deadline(); !ok {
			f.t.Error("WSL cleanup context has no deadline")
		}
		return procexec.ExecResult{ExitCode: f.reapStatus, Stderr: []byte("survivors")}, nil
	case slices.Contains(spec.Argv, "-i"):
		if f.onRun != nil {
			f.onRun()
		}
		return f.runResult, f.runErr
	default:
		return procexec.ExecResult{Stdout: []byte(f.toolOutput + argv)}, nil
	}
}

func (f *fakeWSL) usedDocker() bool {
	for _, call := range f.calls {
		if strings.HasPrefix(call.Argv[0], "docker") {
			return true
		}
	}
	return false
}

func (f *fakeWSL) runs() [][]string {
	var runs [][]string
	for _, call := range f.calls {
		if call.Argv[0] != "git" && slices.Contains(call.Argv, "-i") {
			runs = append(runs, call.Argv)
		}
	}
	return runs
}

func (f *fakeWSL) scriptCalls(script string) [][]string {
	var calls [][]string
	for _, call := range f.calls {
		if slices.Contains(call.Argv, script) {
			calls = append(calls, call.Argv)
		}
	}
	return calls
}

func (f *fakeWSL) scriptArgs(script string) [][]string {
	var args [][]string
	for _, argv := range f.scriptCalls(script) {
		args = append(args, argv[slices.Index(argv, script)+2:])
	}
	return args
}

func wslSnapshotFixture(t *testing.T) (host, snapshot string) {
	t.Helper()
	host = filepath.Join(t.TempDir(), "work space")
	snapshot = filepath.Join(host, ".gsd", "runtime", "tmp", "gsd-ci-check-0011223344556677")
	if err := os.MkdirAll(filepath.Join(snapshot, "nested", "module"), 0o700); err != nil {
		t.Fatal(err)
	}
	return host, snapshot
}

func wslTestSpec(snapshot string) GuestExecSpec {
	return GuestExecSpec{
		WorkspaceRoot: snapshot, Dir: filepath.FromSlash("nested/module"),
		Env: ChildEnvironment(snapshot), Argv: []string{"go", "test", "-race", "./..."},
	}
}

func envValue(argv []string, name string) string {
	for _, arg := range argv {
		if value, ok := strings.CutPrefix(arg, name+"="); ok {
			return value
		}
	}
	return ""
}

func TestExplicitWSLSelectionNeverFallsBackToDocker(t *testing.T) {
	for _, tc := range []struct {
		name    string
		missing string
		want    string
	}{
		{name: "go", missing: "go", want: "Go toolchain not found"},
		{name: "compiler", missing: "cc", want: "gcc libc6-dev"},
		{name: "headers", missing: "headers", want: "C library headers"},
		{name: "git", missing: "git", want: "git not found"},
		{name: "workspace mount", missing: "workspace", want: "not visible"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeWSL(t)
			delete(fake.qualify, tc.missing)
			guest, err := ResolveLinuxGuest(context.Background(), t.TempDir(), PrePRConfig{WSLDistro: "Ubuntu-26.04"})
			if err == nil || guest != nil {
				t.Fatalf("guest=%#v err=%v, want unavailable", guest, err)
			}
			if !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Ubuntu-26.04") {
				t.Fatalf("diagnostic %q lacks %q", err, tc.want)
			}
			if fake.usedDocker() {
				t.Fatalf("explicit WSL selection consulted Docker: %#v", fake.calls)
			}
		})
	}
}

func TestExplicitWSLSelectionSelectsConfiguredDistroWithoutDocker(t *testing.T) {
	fake := newFakeWSL(t)
	guest, err := ResolveLinuxGuest(context.Background(), t.TempDir(), PrePRConfig{
		WSLDistro: "Ubuntu-26.04", DockerImage: "golang:test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := LinuxGuestBackend(guest); got != "wsl:Ubuntu-26.04" {
		t.Fatalf("backend=%q", got)
	}
	for _, call := range fake.calls {
		if !slices.Contains(call.Argv, "Ubuntu-26.04") {
			t.Fatalf("probe did not target the configured distribution: %q", call.Argv)
		}
	}
	if fake.usedDocker() {
		t.Fatal("explicit WSL selection consulted Docker")
	}
}

func TestExplicitWSLSelectionReportsMissingDistribution(t *testing.T) {
	fake := newFakeWSL(t)
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		fake.calls = append(fake.calls, spec)
		return procexec.ExecResult{ExitCode: 1, Stdout: []byte("There is no distribution with the supplied name.")}, nil
	}
	_, err := ResolveLinuxGuest(context.Background(), t.TempDir(), PrePRConfig{WSLDistro: "Missing"})
	if err == nil || !strings.Contains(err.Error(), "no distribution") || fake.usedDocker() {
		t.Fatalf("err=%v docker=%v", err, fake.usedDocker())
	}
}

func TestWSLGuestRefusesRootsThatAreNotContainedSnapshots(t *testing.T) {
	fake := newFakeWSL(t)
	host, _ := wslSnapshotFixture(t)
	runner := wslLinuxGuestRunner{executable: "wsl.exe", distro: "Ubuntu-26.04", hostRoot: host}
	for _, root := range []string{host, filepath.Join(host, ".gsd", "runtime", "tmp"), t.TempDir()} {
		if _, err := runner.Exec(context.Background(), GuestExecSpec{
			WorkspaceRoot: root, Dir: ".", Env: ChildEnvironment(root), Argv: []string{"go", "test"},
		}); err == nil {
			t.Fatalf("live or foreign root %s was carried into the guest", root)
		}
	}
	if len(fake.runs()) != 0 || len(fake.scriptArgs(wslMaterializeScript)) != 0 {
		t.Fatalf("guest was mutated for a refused root: %#v", fake.calls)
	}
}

func TestWSLGuestRunsSnapshotWithOwnedScratchAndTranslatedEnvironment(t *testing.T) {
	fake := newFakeWSL(t)
	host, snapshot := wslSnapshotFixture(t)
	fake.runResult = procexec.ExecResult{ExitCode: 3}
	fake.qualify["git"] = "/opt/git/bin/git"
	runner := wslLinuxGuestRunner{executable: "wsl.exe", distro: "Ubuntu-26.04", hostRoot: host}
	for range 2 {
		result, err := runner.Exec(context.Background(), wslTestSpec(snapshot))
		if err != nil || result.ExitCode != 3 {
			t.Fatalf("guest exit status was not preserved: %#v %v", result, err)
		}
	}
	runs, created, reaped := fake.runs(), fake.scriptArgs(wslMaterializeScript), fake.scriptArgs(wslReapScript)
	if len(runs) != 2 || len(created) != 2 || len(reaped) != 2 {
		t.Fatalf("runs=%d created=%d reaped=%d", len(runs), len(created), len(reaped))
	}
	prefix := "/tmp/gsd-ci-" + guestPathID(host)
	var nonces []string
	for i, argv := range runs {
		nonce := created[i][1]
		nonces = append(nonces, nonce)
		// A stable path across runs lets Go reuse its build cache.
		scratch := prefix + "-0"
		if created[i][0] != prefix || len(nonce) != 32 {
			t.Fatalf("prefix=%q nonce=%q", created[i][0], nonce)
		}
		if reaped[i][0] != prefix || reaped[i][1] != nonce || reaped[i][2] != "/tmp" {
			t.Fatalf("cleanup targeted %q, want run %s", reaped[i], nonce)
		}
		if !strings.HasSuffix(created[i][2], ".bundle") || !strings.HasPrefix(created[i][2], "/mnt/c") ||
			!strings.Contains(created[i][2], "work space") {
			t.Fatalf("snapshot was not carried as a translated bundle: %q", created[i][2])
		}
		repo := path.Join(scratch, "repo")
		cd := slices.Index(argv, "--cd")
		if cd < 0 || argv[cd+1] != repo+"/nested/module" {
			t.Fatalf("guest directory: %q", argv)
		}
		if got := envValue(argv, "GSD_GUEST_RUN"); got != nonce {
			t.Fatalf("GSD_GUEST_RUN=%q, want %q", got, nonce)
		}
		// Setup processes need the marker too, or cancellation cannot find them.
		if got := envValue(fake.scriptCalls(wslMaterializeScript)[i], "GSD_GUEST_RUN"); got != nonce {
			t.Fatalf("setup GSD_GUEST_RUN=%q, want %q", got, nonce)
		}
		// The slot's bin holds only the qualified git, so it wins over any other.
		guestPath := envValue(argv, "PATH")
		if !strings.HasPrefix(guestPath, scratch+"/bin:/home/dev/sdk/go/bin:") || strings.Contains(guestPath, "/mnt/") {
			t.Fatalf("PATH=%q", guestPath)
		}
		if len(created[i]) != 7 || created[i][6] != "/opt/git/bin/git" {
			t.Fatalf("setup was not given the qualified git: %q", created[i])
		}
		if got := envValue(argv, "TMPDIR"); got != repo+"/.gsd/runtime/tmp" {
			t.Fatalf("TMPDIR=%q", got)
		}
		if got := envValue(argv, "GIT_CEILING_DIRECTORIES"); got != scratch {
			t.Fatalf("GIT_CEILING_DIRECTORIES=%q, want %q", got, scratch)
		}
		if got := envValue(argv, "GOCACHE"); !strings.Contains(got, "/.gsd/runtime/preprci-wsl-cache/") {
			t.Fatalf("GOCACHE left the workspace: %q", got)
		}
	}
	if nonces[0] == nonces[1] {
		t.Fatalf("runs share owner %q", nonces[0])
	}
	matches, err := filepath.Glob(filepath.Join(host, ".gsd", "runtime", "tmp", "*.bundle"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("host bundle left behind: %v %v", matches, err)
	}
}

func TestWSLGuestCancellationReapsGuestProcessesBeforeReturning(t *testing.T) {
	fake := newFakeWSL(t)
	host, snapshot := wslSnapshotFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fake.onRun = cancel
	fake.runErr = context.Canceled
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: host}
	_, err := runner.Exec(ctx, wslTestSpec(snapshot))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if len(fake.reapCtxErr) != 1 || fake.reapCtxErr[0] != nil {
		t.Fatalf("cleanup calls=%v, want one with a live context", fake.reapCtxErr)
	}
}

func TestWSLGuestCancellationDuringSetupStillCleansScratch(t *testing.T) {
	fake := newFakeWSL(t)
	host, snapshot := wslSnapshotFixture(t)
	fake.setupErr = context.Canceled
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: host}
	if _, err := runner.Exec(context.Background(), wslTestSpec(snapshot)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if len(fake.runs()) != 0 || len(fake.scriptArgs(wslReapScript)) != 1 {
		t.Fatalf("setup cancellation left scratch: runs=%d calls=%#v", len(fake.runs()), fake.calls)
	}
}

func TestWSLGuestSurfacesCleanupFailure(t *testing.T) {
	fake := newFakeWSL(t)
	host, snapshot := wslSnapshotFixture(t)
	fake.reapStatus = 66
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: host}
	_, err := runner.Exec(context.Background(), wslTestSpec(snapshot))
	if err == nil || !strings.Contains(err.Error(), "clean up") || !strings.Contains(err.Error(), "survivors") {
		t.Fatalf("cleanup failure hidden: %v", err)
	}
	// A setup or cleanup failure must not be mistaken for a test exit status.
	if strings.Contains(err.Error(), ": exit ") {
		t.Fatalf("cleanup failure reads as an executed test failure: %v", err)
	}
}

func TestWSLGuestRequiresAndForwardsPublishedFixturesForGSD(t *testing.T) {
	fake := newFakeWSL(t)
	host, snapshot := wslSnapshotFixture(t)
	if err := os.WriteFile(filepath.Join(host, "go.mod"), []byte("module github.com/softwaresalt/GSD\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveLinuxGuest(context.Background(), host, PrePRConfig{WSLDistro: "Ubuntu-26.04"})
	if err == nil || !strings.Contains(err.Error(), "published-backlogit") || fake.usedDocker() {
		t.Fatalf("missing fixtures did not fail closed: %v", err)
	}

	fixtures := filepath.Join(host, ".gsd", "runtime", "tmp", "published-backlogit")
	if err := os.MkdirAll(fixtures, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"backlogit", "backlogit-legacy"} {
		if err := os.WriteFile(filepath.Join(fixtures, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: host}
	if _, err := runner.Exec(context.Background(), wslTestSpec(snapshot)); err != nil {
		t.Fatal(err)
	}
	created, argv := fake.scriptArgs(wslMaterializeScript)[0], fake.runs()[0]
	if !strings.HasSuffix(created[4], "/published-backlogit/backlogit") ||
		!strings.HasSuffix(created[5], "/published-backlogit/backlogit-legacy") {
		t.Fatalf("fixtures not materialized: %q", created)
	}
	scratch := created[0] + "-0"
	if envValue(argv, "GSD_TEST_BACKLOGIT") != scratch+"/fixtures/backlogit" ||
		envValue(argv, "GSD_TEST_BACKLOGIT_LEGACY") != scratch+"/fixtures/backlogit-legacy" ||
		envValue(argv, "GSD_REQUIRE_PUBLISHED_BACKLOGIT") != "true" {
		t.Fatalf("fixture environment missing: %q", argv)
	}
}

func TestWSLFingerprintTracksDistributionAndToolchain(t *testing.T) {
	fake := newFakeWSL(t)
	runner := wslLinuxGuestRunner{executable: "wsl.exe", distro: "Ubuntu-26.04", hostRoot: t.TempDir()}
	fingerprint := func() string {
		t.Helper()
		value, err := LinuxGuestFingerprint(context.Background(), runner.hostRoot, runner)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	base := fingerprint()
	if again := fingerprint(); again != base {
		t.Fatal("unchanged guest changed its fingerprint")
	}
	seen := map[string]string{base: "base"}
	writeFixtures := func(content string) {
		for _, name := range []string{"backlogit", "backlogit-legacy"} {
			writePrePRFixture(t, runner.hostRoot, ".gsd/runtime/tmp/published-backlogit/"+name, name+content)
		}
	}
	for _, change := range []struct {
		name  string
		apply func()
	}{
		{name: "go version", apply: func() { fake.qualify["goversion"] = "go1.25.0" }},
		{name: "go location", apply: func() { fake.qualify["go"] = "/usr/local/go/bin/go" }},
		{name: "compiler", apply: func() { fake.qualify["cc"] = "/usr/bin/clang" }},
		{name: "tool output", apply: func() { fake.toolOutput = "upgraded " }},
		{name: "distribution", apply: func() { runner.distro = "Debian" }},
		{name: "fixtures added", apply: func() { writeFixtures("one") }},
		{name: "fixture bytes", apply: func() { writeFixtures("two") }},
	} {
		change.apply()
		value := fingerprint()
		if previous, ok := seen[value]; ok {
			t.Fatalf("%s change did not invalidate fingerprint (matches %s)", change.name, previous)
		}
		seen[value] = change.name
	}
}

func TestSnapshotPreservesExecutableModes(t *testing.T) {
	ws := t.TempDir()
	mustGitInitPrePR(t, ws)
	writePrePRFixture(t, ws, "tool.sh", "#!/bin/sh\n")
	writePrePRFixture(t, ws, "plain.txt", "plain\n")
	writePrePRFixture(t, ws, ".gitignore", "ignored/\n")
	writePrePRFixture(t, ws, "ignored/forced.sh", "#!/bin/sh\n")
	gitSkillCPath(t, ws, "add", "-A")
	gitSkillCPath(t, ws, "add", "-f", "ignored/forced.sh")
	gitSkillCPath(t, ws, "update-index", "--chmod=+x", "tool.sh", "ignored/forced.sh")
	gitSkillCPath(t, ws, "commit", "-qm", "fixture")
	snapshot, err := CreateContainedSnapshot(context.Background(), ws, "HEAD", PrePRConfig{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveContainedSnapshot(ws, snapshot) })
	listing := gitSkillCPath(t, snapshot, "ls-tree", "-r", "HEAD")
	if !strings.Contains(listing, "\tignored/forced.sh") {
		t.Fatalf("tracked file matching .gitignore was dropped from the snapshot:\n%s", listing)
	}
	for _, line := range strings.Split(listing, "\n") {
		switch {
		case strings.HasSuffix(line, ".sh") && !strings.HasPrefix(line, "100755 "):
			t.Fatalf("executable bit lost: %s", line)
		case strings.HasSuffix(line, "\tplain.txt") && !strings.HasPrefix(line, "100644 "):
			t.Fatalf("plain file mode changed: %s", line)
		}
	}
}

func TestWSLBundleCarriesExactSnapshotCommit(t *testing.T) {
	host := filepath.Join(t.TempDir(), "work space")
	if err := os.MkdirAll(host, 0o700); err != nil {
		t.Fatal(err)
	}
	mustGitInitPrePR(t, host)
	writePrePRFixture(t, host, "tracked.txt", "fixture\n")
	commitAllPrePR(t, host, "fixture")
	snapshot, err := CreateContainedSnapshot(context.Background(), host, "HEAD", PrePRConfig{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveContainedSnapshot(host, snapshot) })
	head, bundle, err := (wslLinuxGuestRunner{}).bundleSnapshot(context.Background(), snapshot, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(bundle) })
	want := gitSkillCPath(t, snapshot, "rev-parse", "HEAD")
	if heads := gitSkillCPath(t, snapshot, "bundle", "list-heads", bundle); head != want ||
		!strings.Contains(heads, want+" refs/heads/main") {
		t.Fatalf("head=%s want=%s bundle heads=%q", head, want, heads)
	}
	if filepath.Dir(bundle) != filepath.Dir(snapshot) {
		t.Fatalf("bundle %s left the runtime tmp directory", bundle)
	}
}

// The guest scripts are POSIX programs, so they are exercised for real on Linux.
func runGuestScript(t *testing.T, script string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "gsd-test"}, args...)...)
	cmd.Dir = "/"
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

// claimScratchSlot lays out a slot the way the materialize script claims one.
func claimScratchSlot(t *testing.T, slot, nonce string) {
	t.Helper()
	if err := os.Symlink(nonce, slot+".owner"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(slot, "repo"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func assertNoScratch(t *testing.T, prefix string) {
	t.Helper()
	left, err := filepath.Glob(prefix + "-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("scratch slot leaked: %v", left)
	}
}

func TestWSLReapScriptRemovesSlotWhenSetupDiesWhileClaimingIt(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("guest scripts run on Linux, not %s", runtime.GOOS)
	}
	parent := t.TempDir()
	prefix := filepath.Join(parent, "gsd-ci-ws")
	nonce := strings.Repeat("4", 32)
	// Setup dies the instant its slot directory exists, as cancellation can make it.
	shim := t.TempDir()
	writePrePRFixture(t, shim, "mkdir", "#!/bin/sh\ncommand -p mkdir \"$@\" && kill -KILL \"$PPID\"\n")
	if err := os.Chmod(filepath.Join(shim, "mkdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	if code, out := runGuestScript(t, wslMaterializeScript, prefix, nonce, "", "", "", ""); code == 0 {
		t.Fatalf("setup was not interrupted: %s", out)
	}
	if _, err := os.Stat(prefix + "-0"); err != nil {
		t.Fatalf("setup did not reach the claim: %v", err)
	}
	if code, out := runGuestScript(t, wslReapScript, prefix, nonce, parent); code != 0 {
		t.Fatalf("reap status=%d output=%s", code, out)
	}
	assertNoScratch(t, prefix)
}

func TestWSLReapScriptRemovesSlotClaimedWhileCleanupIsUnderWay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("guest scripts run on Linux, not %s", runtime.GOOS)
	}
	parent := t.TempDir()
	prefix := filepath.Join(parent, "gsd-ci-ws")
	nonce := strings.Repeat("a", 32)
	ready := filepath.Join(t.TempDir(), "ready")
	// Stands in for a setup that only claims its slot after cleanup has started.
	late := exec.Command("sh", "-c",
		`trap 'ln -sn "$2" "$1.owner"; mkdir "$1"; exit 0' TERM; : >"$3"; sleep 30 & wait`,
		"late-setup", prefix+"-0", nonce, ready)
	late.Dir = "/"
	late.Env = []string{"GSD_GUEST_RUN=" + nonce, "PATH=/usr/bin:/bin"}
	if err := late.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = late.Wait(); close(done) }()
	t.Cleanup(func() { _ = late.Process.Kill(); <-done })
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("late setup never became ready")
		}
	}
	if code, out := runGuestScript(t, wslReapScript, prefix, nonce, parent); code != 0 {
		t.Fatalf("reap status=%d output=%s", code, out)
	}
	assertNoScratch(t, prefix)
}

func TestWSLReapScriptKillsOwnedProcessesAndRemovesScratch(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("guest scripts run on Linux, not %s", runtime.GOOS)
	}
	parent := t.TempDir()
	prefix := filepath.Join(parent, "gsd-ci-ws")
	nonce, otherNonce := strings.Repeat("5", 32), strings.Repeat("6", 32)
	scratch, neighbour := prefix+"-1", prefix+"-0"
	claimScratchSlot(t, scratch, nonce)
	claimScratchSlot(t, neighbour, otherNonce)
	marked := exec.Command("sleep", "60")
	marked.Dir = "/"
	marked.Env = []string{"GSD_GUEST_RUN=" + nonce}
	inScratch := exec.Command("sleep", "60")
	inScratch.Dir = filepath.Join(scratch, "repo")
	inScratch.Env = []string{}
	foreign := exec.Command("sleep", "60")
	foreign.Dir = neighbour
	foreign.Env = []string{"GSD_GUEST_RUN=" + otherNonce}
	exited := map[*exec.Cmd]chan struct{}{}
	for _, cmd := range []*exec.Cmd{marked, inScratch, foreign} {
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		exited[cmd] = done
		go func() { _ = cmd.Wait(); close(done) }()
		t.Cleanup(func() { _ = cmd.Process.Kill(); <-done })
	}
	if code, out := runGuestScript(t, wslReapScript, prefix, nonce, parent); code != 0 {
		t.Fatalf("reap status=%d output=%s", code, out)
	}
	for _, cmd := range []*exec.Cmd{marked, inScratch} {
		select {
		case <-exited[cmd]:
		case <-time.After(5 * time.Second):
			t.Fatal("owned guest process survived cleanup")
		}
	}
	select {
	case <-exited[foreign]:
		t.Fatal("cleanup killed another run's process")
	default:
	}
	if _, err := os.Stat(scratch); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("scratch remains: %v", err)
	}
	if _, err := os.Lstat(scratch + ".owner"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("claim remains: %v", err)
	}
	for _, kept := range []string{neighbour, neighbour + ".owner"} {
		if _, err := os.Lstat(kept); err != nil {
			t.Fatalf("another run's scratch was removed: %v", err)
		}
	}
}

func TestWSLReapScriptWithoutOwnedScratchTouchesNothing(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("guest scripts run on Linux, not %s", runtime.GOOS)
	}
	parent := t.TempDir()
	prefix := filepath.Join(parent, "gsd-ci-ws")
	nonce := strings.Repeat("7", 32)
	claimScratchSlot(t, prefix+"-0", strings.Repeat("8", 32))
	// A run cancelled before claiming a slot must not match unrelated processes.
	bystander := exec.Command("sleep", "60")
	bystander.Dir = "/"
	bystander.Env = []string{}
	if err := bystander.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = bystander.Wait(); close(done) }()
	t.Cleanup(func() { _ = bystander.Process.Kill(); <-done })
	if code, out := runGuestScript(t, wslReapScript, prefix, nonce, parent); code != 0 {
		t.Fatalf("reap status=%d output=%s", code, out)
	}
	select {
	case <-done:
		t.Fatal("cleanup killed an unrelated process")
	default:
	}
	if _, err := os.Stat(filepath.Join(prefix+"-0", "repo")); err != nil {
		t.Fatalf("foreign scratch removed: %v", err)
	}
	for _, args := range [][]string{
		{filepath.Join(t.TempDir(), "gsd-ci-ws"), nonce, parent},
		{parent, nonce, parent},
		{prefix, "", parent},
	} {
		if code, _ := runGuestScript(t, wslReapScript, args...); code == 0 {
			t.Fatalf("reap accepted %q", args)
		}
	}
}

func TestWSLMaterializeScriptChecksOutTheExactSnapshot(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("guest scripts run on Linux, not %s", runtime.GOOS)
	}
	source := t.TempDir()
	mustGitInitPrePR(t, source)
	gitSkillCPath(t, source, "checkout", "-q", "-B", "main")
	writePrePRFixture(t, source, "tool.sh", "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(source, "tool.sh"), 0o700); err != nil {
		t.Fatal(err)
	}
	commitAllPrePR(t, source, "fixture")
	head := gitSkillCPath(t, source, "rev-parse", "HEAD")
	bundle := filepath.Join(t.TempDir(), "with space.bundle")
	gitSkillCPath(t, source, "bundle", "create", bundle, "HEAD", "refs/heads/main")

	parent := t.TempDir()
	prefix := filepath.Join(parent, "gsd-ci-ws")
	// Stands in for a qualified git that is not the one first on PATH: a wrapper
	// that finds its program next to itself, in an awkwardly named directory.
	tools := filepath.Join(t.TempDir(), "other git's")
	writePrePRFixture(t, tools, "git", "#!/bin/sh\nexec \"$(dirname \"$0\")/real\" \"$@\"\n")
	writePrePRFixture(t, tools, "real", "#!/bin/sh\necho \"qualified $*\"\n")
	qualifiedGit := filepath.Join(tools, "git")
	for _, name := range []string{"git", "real"} {
		if err := os.Chmod(filepath.Join(tools, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	materialize := func(nonce string) string {
		t.Helper()
		code, out := runGuestScript(t, wslMaterializeScript, prefix, nonce, bundle, head, "", "", qualifiedGit)
		if code != 0 {
			t.Fatalf("materialize status=%d output=%s", code, out)
		}
		return strings.TrimSpace(out)
	}
	first := strings.Repeat("1", 32)
	if got := materialize(first); got != prefix+"-0" {
		t.Fatalf("first slot=%q", got)
	}
	if out, err := exec.Command(filepath.Join(prefix+"-0", "bin", "git"), "a  b").Output(); err != nil || string(out) != "qualified a  b\n" {
		t.Fatalf("slot git is not the qualified one: %q %v", out, err)
	}
	repo := filepath.Join(prefix+"-0", "repo")
	if got := gitSkillCPath(t, repo, "rev-parse", "HEAD"); got != head {
		t.Fatalf("guest HEAD=%s want %s", got, head)
	}
	info, err := os.Stat(filepath.Join(repo, "tool.sh"))
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("executable bit lost: %v %v", info, err)
	}
	// A concurrent run never shares a slot, and a freed slot is reused.
	if got := materialize(strings.Repeat("2", 32)); got != prefix+"-1" {
		t.Fatalf("concurrent slot=%q", got)
	}
	if code, out := runGuestScript(t, wslReapScript, prefix, first, parent); code != 0 {
		t.Fatalf("reap status=%d output=%s", code, out)
	}
	if got := materialize(strings.Repeat("3", 32)); got != prefix+"-0" {
		t.Fatalf("freed slot=%q", got)
	}
	// The usual git is a native binary. The product refuses to run "#!" files,
	// so the slot's git must still pass that check.
	nativeGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	code, out := runGuestScript(t, wslMaterializeScript, prefix, strings.Repeat("4", 32), bundle, head, "", "", nativeGit)
	if code != 0 {
		t.Fatalf("materialize status=%d output=%s", code, out)
	}
	slotGit := filepath.Join(strings.TrimSpace(out), "bin", "git")
	if err := procexec.RejectScriptExecutable(slotGit, ""); err != nil {
		t.Fatalf("product code could not run the slot's git: %v", err)
	}
	if out, err := exec.Command(slotGit, "--version").Output(); err != nil || !strings.HasPrefix(string(out), "git version ") {
		t.Fatalf("slot git does not run: %q %v", out, err)
	}
}
