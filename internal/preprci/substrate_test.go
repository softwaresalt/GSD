package preprci

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/softwaresalt/GSD/internal/version"
)

func TestPrePRCISubstrateDiscoverTargetsAndReportsUnregistered(t *testing.T) {
	ws := t.TempDir()
	for _, rel := range []string{"go.mod", "app/Cargo.toml", "vendor/v/package.json", ".bin/cache/go.mod", ".copilot/session-state/go.mod", "web/package.json"} {
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	targets, err := DiscoverAdapterTargets(ws, []Adapter{fakeAdapter{id: "golang"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 3 || targets[0].ModuleRootRel != "." || targets[0].AdapterID != "golang" {
		t.Fatalf("unexpected targets: %#v", targets)
	}
	if targets[1].AdapterID != "ADAPTER_NOT_REGISTERED_INFO" {
		t.Fatalf("unregistered target not reported: %#v", targets[1])
	}
}

func TestDiscoverAdapterTargetsSkipsDotPrefixedDirectoriesByDefault(t *testing.T) {
	ws := t.TempDir()
	for _, rel := range []string{
		".worktrees/agent/go.mod",
		".proof-scratch/proof/go.mod",
		".hidden/cache/go.mod",
		"nested/.hidden/go.mod",
		"legitimate/nested/go.mod",
	} {
		writePrePRFixture(t, ws, rel, "fixture")
	}

	targets, err := DiscoverAdapterTargets(ws, []Adapter{fakeAdapter{id: "golang"}})
	if err != nil {
		t.Fatal(err)
	}
	roots := adapterTargetRoots(targets)
	if !slices.Equal(roots, []string{"legitimate/nested"}) {
		t.Fatalf("discovered roots = %v, want only legitimate nested module", roots)
	}
}

func TestDiscoverAdapterTargetsSkipsDefaultNonDotRoots(t *testing.T) {
	ws := t.TempDir()
	for _, rel := range []string{
		"references/example/go.mod",
		"vendor/example/go.mod",
		"node_modules/example/go.mod",
		"legitimate/go.mod",
	} {
		writePrePRFixture(t, ws, rel, "fixture")
	}

	targets, err := DiscoverAdapterTargets(ws, []Adapter{fakeAdapter{id: "golang"}})
	if err != nil {
		t.Fatal(err)
	}
	roots := adapterTargetRoots(targets)
	if !slices.Equal(roots, []string{"legitimate"}) {
		t.Fatalf("discovered roots = %v, want only legitimate module", roots)
	}
}

func TestDiscoverAdapterTargetsHonorsConfiguredExcludedRoots(t *testing.T) {
	ws := t.TempDir()
	writePrePRFixture(t, ws, ".gsd/config.yaml", "workflow:\n  pre_pr:\n    excluded_roots:\n      - scratch_out\n      - unicodeſ\n")
	excludedRoot := "scratch_out"
	if runtime.GOOS == "windows" {
		excludedRoot = strings.ToUpper(excludedRoot)
	}
	writePrePRFixture(t, ws, excludedRoot+"/generated/go.mod", "fixture")
	writePrePRFixture(t, ws, "unicodeS/generated/go.mod", "fixture")
	writePrePRFixture(t, ws, "legitimate/go.mod", "fixture")

	targets, err := DiscoverAdapterTargets(ws, []Adapter{fakeAdapter{id: "golang"}})
	if err != nil {
		t.Fatal(err)
	}
	roots := adapterTargetRoots(targets)
	wantRoots := []string{"legitimate", "unicodeS/generated"}
	if !slices.Equal(roots, wantRoots) {
		t.Fatalf("discovered roots = %v, want %v", roots, wantRoots)
	}
}

func writePrePRFixture(t *testing.T, ws, rel, content string) {
	t.Helper()
	target := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func adapterTargetRoots(targets []AdapterTarget) []string {
	roots := make([]string, 0, len(targets))
	for _, target := range targets {
		roots = append(roots, target.ModuleRootRel)
	}
	return roots
}

func TestPrePRCISubstrateSnapshotLifecycle(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd", "runtime", "tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.invalid"},
		{"git", "config", "user.name", "Test"},
	} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	if err := os.WriteFile(filepath.Join(ws, "tracked.txt"), []byte("ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "tracked.txt"}, {"git", "commit", "-m", "fixture"}} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	if _, err := CreateContainedSnapshot(context.Background(), ws, "HEAD", PrePRConfig{}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
}

func TestPrePRCISnapshotRejectsEscapingRuntimeTmp(t *testing.T) {
	ws := t.TempDir()
	mustGitInitPrePR(t, ws)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "tracked.txt"), []byte("fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commitAllPrePR(t, ws, "fixture")
	runtimeRoot := filepath.Join(ws, ".gsd", "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(runtimeRoot, "tmp")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := CreateContainedSnapshot(context.Background(), ws, "HEAD", PrePRConfig{}); err == nil {
		t.Fatal("escaping runtime tmp symlink accepted")
	}
}

func TestPruneStaleRuntimeSnapshots(t *testing.T) {
	ws := t.TempDir()
	tmpRoot := filepath.Join(ws, ".gsd", "runtime", "tmp")
	old := filepath.Join(tmpRoot, "gsd-ci-check-old")
	recent := filepath.Join(tmpRoot, "gsd-ci-check-recent")
	unrelated := filepath.Join(tmpRoot, "operator-data")
	for _, dir := range []string{old, recent, unrelated} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	aged := time.Now().Add(-8 * 24 * time.Hour)
	for _, dir := range []string{old, unrelated} {
		if err := os.Chtimes(dir, aged, aged); err != nil {
			t.Fatal(err)
		}
	}
	mustGitInitPrePR(t, ws)
	writePrePRFixture(t, ws, "tracked.txt", "fixture")
	commitAllPrePR(t, ws, "fixture")
	snapshot, err := CreateContainedSnapshot(context.Background(), ws, "HEAD", PrePRConfig{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveContainedSnapshot(ws, snapshot) })
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale snapshot remains: %v", err)
	}
	for _, dir := range []string{recent, unrelated} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("non-stale or unrelated directory removed: %s: %v", dir, err)
		}
	}
}

func TestGenericCIGatesScopeToCandidateDelta(t *testing.T) {
	ws := t.TempDir()
	for _, argv := range [][]string{
		{"git", "init", "-q"},
		{"git", "config", "user.email", "test@example.invalid"},
		{"git", "config", "user.name", "Test"},
	} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}

	}
	for rel, content := range map[string]string{
		"legacy.md":   "## no historical H1\n",
		"legacy.bin":  "historical\r\n",
		"changed.txt": "before\n",
	} {
		if err := os.WriteFile(filepath.Join(ws, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"git", "add", "."}, {"git", "commit", "-m", "baseline"}} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	base := gitSkillCPath(t, ws, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(ws, "changed.txt"), []byte("after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "current.md"), []byte("# current\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "."}, {"git", "commit", "-m", "candidate"}} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	report, err := RunGenericCIGates(context.Background(), ws, base)
	if err != nil || !report.Pass {
		t.Fatalf("delta-scoped report=%#v err=%v", report, err)
	}
}

func TestGenericCIGatesHandleDeletedBinaryAndManagedLineEndings(t *testing.T) {
	ws := t.TempDir()
	mustGitInitPrePR(t, ws)
	for rel, data := range map[string][]byte{
		"deleted.md":     []byte("# deleted\n"),
		"asset.bin":      {0x00, 0xff, 0x0d},
		"windows.txt":    []byte("one\r\ntwo\r\n"),
		".gitattributes": []byte("asset.bin -text\nwindows.txt text eol=crlf\n"),
	} {
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commitAllPrePR(t, ws, "base")
	base := gitSkillCPath(t, ws, "rev-parse", "HEAD")
	commitChangesPrePR(t, ws, func() error {
		if err := os.Remove(filepath.Join(ws, "deleted.md")); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(ws, "asset.bin"), []byte{0xff, 0x00, 0x0d, 0xfe}, 0o600)
	}, "candidate")
	report, err := RunGenericCIGates(context.Background(), ws, base)
	if err != nil || !report.Pass {
		t.Fatalf("valid binary/deletion rejected: report=%#v err=%v", report, err)
	}
}

func TestMarkdownGateRejectsFrontmatterAndCountsBodyH1(t *testing.T) {
	ws := t.TempDir()
	mustGitInitPrePR(t, ws)
	if err := os.WriteFile(filepath.Join(ws, ".gitattributes"), []byte("*.md text eol=lf\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commitAllPrePR(t, ws, "base")
	base := gitSkillCPath(t, ws, "rev-parse", "HEAD")
	for _, tc := range []struct {
		name string
		data string
		pass bool
	}{
		{name: "frontmatter H1 ignored", data: "---\ntitle: \"# metadata\"\n---\n\n# body\n", pass: true},
		{name: "whitespace frontmatter H1 ignored", data: "--- \ntitle: \"# metadata\"\n---\t\n\n# body\n", pass: true},
		{name: "invalid frontmatter", data: "---\ntitle: [unterminated\n---\n\n# body\n", pass: false},
		{name: "whitespace opening invalid frontmatter", data: "--- \ntitle: [unterminated\n--- \n\n# body\n", pass: false},
		{name: "whitespace closing invalid frontmatter", data: "---\ntitle: [unterminated\n--- \n\n# body\n", pass: false},
		{name: "two body H1", data: "---\ntitle: fixture\n---\n\n# one\n# two\n", pass: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(ws, "fixture.md"), []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			commitAllPrePR(t, ws, tc.name)
			report, err := RunGenericCIGates(context.Background(), ws, base)
			if err != nil {
				t.Fatal(err)
			}
			if report.Pass != tc.pass {
				t.Fatalf("report=%#v want pass=%v", report, tc.pass)
			}
		})
	}
}

func mustGitInitPrePR(t *testing.T, ws string) {
	t.Helper()
	for _, argv := range [][]string{
		{"git", "init", "-q"},
		{"git", "config", "user.email", "test@example.invalid"},
		{"git", "config", "user.name", "Test"},
		{"git", "config", "core.autocrlf", "false"},
	} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
}

func commitAllPrePR(t *testing.T, ws, message string) {
	t.Helper()
	commitChangesPrePR(t, ws, nil, message)
}

func commitChangesPrePR(t *testing.T, ws string, change func() error, message string) {
	t.Helper()
	if change != nil {
		if err := change(); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"git", "add", "-A"}, {"git", "commit", "-qm", message}} {
		result, err := procexec.ExecFixedArgv(context.Background(), procexec.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
}

func gitSkillCPath(t *testing.T, workspace string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = workspace
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestTarSymlinkAndOptionInjectionRefusal(t *testing.T) {
	if err := ValidateWSLDistro("-bad"); err == nil {
		t.Fatal("leading option accepted")
	}
	if err := ValidateDockerImage("-bad"); err == nil {
		t.Fatal("leading option accepted")
	}
	ws := t.TempDir()
	tarPath := filepath.Join(ws, "bad.tar")
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("not a tar")); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if err := ValidateTarNoLinks(tarPath); err == nil {
		t.Fatal("invalid tar accepted")
	}
}

func TestIsolatedLinuxClassification(t *testing.T) {
	if got := ClassifyLinuxResult(false, procexec.ExecResult{}, nil); got != IsolatedLinuxUnavailable {
		t.Fatalf("host-only result mislabeled isolated: %q", got)
	}
	if got := ClassifyLinuxResult(true, procexec.ExecResult{}, nil); got != IsolatedLinuxExecutedPass {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyLinuxResult(true, procexec.ExecResult{ExitCode: 1}, nil); got != IsolatedLinuxExecutedFail {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyLinuxResult(true, procexec.ExecResult{}, os.ErrNotExist); got != IsolatedLinuxUnavailable {
		t.Fatalf("got %q", got)
	}
}

func TestLinuxGuestFingerprintUsesBoundedFixedArgvProbes(t *testing.T) {
	workspace := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })

	var calls []procexec.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		calls = append(calls, spec)
		stdout := strings.Join(spec.Argv, "\x00")
		if slices.Contains(spec.Argv, "inspect") {
			stdout = "sha256:" + strings.Repeat("a", 64) + "|golang:test@sha256:" + strings.Repeat("b", 64) + "|linux|amd64"
		}
		return procexec.ExecResult{
			Stdout: []byte(stdout),
		}, nil
	}

	for _, tc := range []struct {
		name  string
		guest GuestRunner
		want  []string
	}{
		{
			name:  "native",
			guest: nativeLinuxGuestRunner{},
			want:  []string{"go\x00version", "go\x00env"},
		},
		{
			name: "wsl",
			guest: wslLinuxGuestRunner{
				executable: "wsl.exe", distro: "Ubuntu-24.04", hostRoot: workspace,
			},
			want: []string{
				"wsl.exe\x00--version",
				"wsl.exe\x00--distribution\x00Ubuntu-24.04\x00--exec\x00cat",
				"wsl.exe\x00--distribution\x00Ubuntu-24.04\x00--exec\x00uname",
				"wsl.exe\x00--distribution\x00Ubuntu-24.04\x00--exec\x00go\x00version",
				"wsl.exe\x00--distribution\x00Ubuntu-24.04\x00--exec\x00go\x00env",
			},
		},
		{
			name: "docker",
			guest: dockerLinuxGuestRunner{
				executable: "docker.exe", image: "golang:test", hostRoot: workspace,
			},
			want: []string{
				"docker.exe\x00version",
				"docker.exe\x00info",
				"docker.exe\x00image\x00inspect",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls = nil
			fingerprint, err := LinuxGuestFingerprint(context.Background(), workspace, tc.guest)
			if err != nil {
				t.Fatal(err)
			}
			if len(fingerprint) != 64 {
				t.Fatalf("fingerprint=%q", fingerprint)
			}
			if len(calls) != len(tc.want) {
				t.Fatalf("probe count=%d, want %d: %#v", len(calls), len(tc.want), calls)
			}
			for i, spec := range calls {
				joined := strings.Join(spec.Argv, "\x00")
				if !strings.HasPrefix(joined, tc.want[i]) {
					t.Fatalf("probe %d argv=%q, want prefix %q", i, joined, tc.want[i])
				}
				if len(spec.Allowlist) != 1 || spec.Allowlist[0] != spec.Argv[0] {
					t.Fatalf("probe %d allowlist=%q argv=%q", i, spec.Allowlist, spec.Argv)
				}
				if spec.MaxOutputBytes <= 0 || spec.MaxOutputBytes > guestFingerprintOutputMax {
					t.Fatalf("probe %d output limit=%d", i, spec.MaxOutputBytes)
				}
			}
		})
	}
}

func TestLinuxGuestFingerprintDetectsSelectedStateAndFailsClosed(t *testing.T) {
	workspace := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })

	imageIdentity := "sha256:" + strings.Repeat("1", 64)
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		joined := strings.Join(spec.Argv, "\x00")
		switch {
		case strings.Contains(joined, "\x00image\x00inspect\x00"):
			return procexec.ExecResult{Stdout: []byte(imageIdentity)}, nil
		case strings.HasPrefix(joined, "docker.exe\x00version"):
			return procexec.ExecResult{Stdout: []byte("27.0.1")}, nil
		case strings.HasPrefix(joined, "docker.exe\x00info"):
			return procexec.ExecResult{Stdout: []byte("daemon-one")}, nil
		case strings.HasPrefix(joined, "docker.exe\x00pull"):
			return procexec.ExecResult{Stdout: []byte("pulled")}, nil
		default:
			return procexec.ExecResult{}, fmt.Errorf("unexpected probe: %q", joined)
		}
	}
	guest := dockerLinuxGuestRunner{
		executable: "docker.exe", image: "golang:test", hostRoot: workspace,
	}
	first, err := LinuxGuestFingerprint(context.Background(), workspace, guest)
	if err != nil {
		t.Fatal(err)
	}
	imageIdentity = "sha256:" + strings.Repeat("2", 64)
	second, err := LinuxGuestFingerprint(context.Background(), workspace, guest)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("Docker image identity mutation did not change fingerprint")
	}

	execGuestFixedArgv = func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
		return procexec.ExecResult{ExitCode: 1, Stderr: []byte("unavailable")}, nil
	}
	if _, err := LinuxGuestFingerprint(context.Background(), workspace, guest); err == nil {
		t.Fatal("failed fixed-argv guest probe did not fail closed")
	}
}

func TestLinuxGuestFingerprintReusesAndPinsExistingDockerImage(t *testing.T) {
	workspace := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })

	local := "sha256:" + strings.Repeat("a", 64)
	pulled := false
	inspected := 0
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		joined := strings.Join(spec.Argv, "\x00")
		switch {
		case strings.Contains(joined, "\x00pull\x00"):
			pulled = true
			return procexec.ExecResult{}, nil
		case strings.Contains(joined, "\x00image\x00inspect\x00"):
			inspected++
			return procexec.ExecResult{Stdout: []byte(local + "|golang:test|linux|arm64")}, nil
		default:
			return procexec.ExecResult{Stdout: []byte(joined)}, nil
		}
	}
	guest := &dockerLinuxGuestRunner{
		executable: "docker.exe", image: "golang:test", hostRoot: workspace,
	}
	if _, err := LinuxGuestFingerprint(context.Background(), workspace, guest); err != nil {
		t.Fatal(err)
	}
	if inspected != 1 {
		t.Fatalf("inspect count=%d, want 1", inspected)
	}
	if pulled {
		t.Fatal("locally available Docker image was pulled")
	}
	if guest.image != local {
		t.Fatalf("selected Docker image=%q, want immutable local %q", guest.image, local)
	}
}

func TestLinuxGuestFingerprintPullsAndPinsMissingDockerImage(t *testing.T) {
	workspace := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	present := false
	var pulled int
	var calls []procexec.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		calls = append(calls, spec)
		joined := strings.Join(spec.Argv, "\x00")
		switch {
		case strings.Contains(joined, "\x00image\x00inspect\x00") && !present:
			return procexec.ExecResult{ExitCode: 1, Stderr: []byte("No such image")}, nil
		case strings.Contains(joined, "\x00image\x00inspect\x00"):
			return procexec.ExecResult{Stdout: []byte("sha256:" + strings.Repeat("c", 64) + "||linux|amd64")}, nil
		case strings.Contains(joined, "\x00pull\x00"):
			pulled++
			present = true
			return procexec.ExecResult{}, nil
		default:
			return procexec.ExecResult{Stdout: []byte(joined)}, nil
		}
	}
	guest := &dockerLinuxGuestRunner{
		executable: "docker.exe", image: "golang:test", hostRoot: workspace,
	}
	if _, err := LinuxGuestFingerprint(context.Background(), workspace, guest); err != nil {
		t.Fatal(err)
	}
	if pulled != 1 {
		t.Fatalf("pull count=%d, want 1", pulled)
	}
	want := "sha256:" + strings.Repeat("c", 64)
	if guest.image != want {
		t.Fatalf("selected Docker image=%q, want immutable %q", guest.image, want)
	}
	calls = nil
	if _, err := guest.Exec(context.Background(), GuestExecSpec{
		WorkspaceRoot: workspace,
		Dir:           ".",
		Env:           ChildEnvironment(workspace),
		Argv:          []string{"go", "test", "./..."},
	}); err != nil {
		t.Fatal(err)
	}
	var createSeen, runSeen bool
	for _, spec := range calls {
		if slices.Contains(spec.Argv, "create") && slices.Contains(spec.Argv, want) {
			createSeen = true
		}
		if slices.Contains(spec.Argv, "run") && slices.Contains(spec.Argv, want) {
			runSeen = true
		}
	}
	if !createSeen || !runSeen {
		t.Fatalf("immutable Docker image was not bound to copy and execution: %#v", calls)
	}
}

func TestWSLGuestUsesNativeCopyAndModuleRoot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	ws := t.TempDir()
	module := filepath.Join(ws, "nested", "module")
	if err := os.MkdirAll(module, 0o700); err != nil {
		t.Fatal(err)
	}
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	var calls []procexec.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		calls = append(calls, spec)
		return procexec.ExecResult{}, nil
	}
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: ws}
	_, err := runner.Exec(context.Background(), GuestExecSpec{
		WorkspaceRoot: ws, Dir: filepath.FromSlash("nested/module"),
		Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	var copied, ranModule bool
	for _, call := range calls {
		joined := strings.Join(call.Argv, " ")
		if slices.Contains(call.Argv, "cp") && strings.Contains(joined, "/mnt/") {
			copied = true
		}
		for i := range call.Argv {
			if call.Argv[i] == "--cd" && i+1 < len(call.Argv) &&
				strings.HasSuffix(filepath.ToSlash(call.Argv[i+1]), "/nested/module") {
				ranModule = true
			}
		}
	}
	if !copied || !ranModule {
		argv := make([][]string, len(calls))
		for i := range calls {
			argv[i] = calls[i].Argv
		}
		t.Fatalf("WSL calls did not copy into native tmpfs and select module root: %#v", argv)
	}
}

func TestWSLCachePathStaysUnderOriginalWorkspaceAndIsKeyed(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "workspace")
	snapshot := "/tmp/gsd-ci-snapshot"
	wslWorkspace := filepath.ToSlash(filepath.Clean(workspace))
	if runtime.GOOS == "windows" {
		var err error
		wslWorkspace, err = windowsPathToWSL(workspace)
		if err != nil {
			t.Fatal(err)
		}
	}
	cacheRoot := path.Join(wslWorkspace, ".gsd/runtime/preprci-wsl-cache", guestPathID(workspace))
	otherCacheRoot := containedWSLGuestCacheRoot(filepath.Join(workspace, "other"))
	if got := containedWSLGuestCacheRoot(workspace); got != cacheRoot {
		t.Fatalf("cache root=%q want %q", got, cacheRoot)
	}

	env := containedWSLGuestEnvironment(cacheRoot, snapshot, ChildEnvironment(workspace))
	joined := strings.Join(env, "\n")
	for _, want := range []string{
		"GOCACHE=" + path.Join(cacheRoot, "go-build"),
		"GOMODCACHE=" + path.Join(cacheRoot, "pkg/mod"),
		"GOPATH=" + path.Join(cacheRoot, "gopath"),
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("workspace-contained cache missing %q in %q", want, joined)
		}
	}
	if cacheRoot == otherCacheRoot {
		t.Fatalf("cache root is not workspace-keyed: %q", cacheRoot)
	}
	if strings.Contains(cacheRoot, snapshot) || strings.Contains(joined, "/var/tmp/") {
		t.Fatalf("cache escaped the original workspace: %q", joined)
	}
}

func TestContainedGuestEnvironmentLeavesWorkspaceDiscoverable(t *testing.T) {
	workspaceEnv := containedGuestEnvironment("/workspace", nil)
	if got := environmentValue(t, workspaceEnv, "GIT_CEILING_DIRECTORIES"); got != "/" {
		t.Fatalf("/workspace ceiling=%q, want /", got)
	}

	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	packageCWD := filepath.Join(workspace, "internal", "cli")
	for _, root := range []string{
		filepath.Join(parent, "sibling"),
		packageCWD,
	} {
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	makePrePRCIHomeFixture(t, parent)
	makePrePRCIHomeFixture(t, filepath.Join(parent, "sibling"))
	makePrePRCIHomeFixture(t, workspace)

	oldCWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(packageCWD); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldCWD) })
	t.Setenv("GSD_HOME", "")
	t.Setenv("HOME", filepath.Join(parent, "isolated-home"))
	t.Setenv("USERPROFILE", filepath.Join(parent, "isolated-home"))

	guestRoot := filepath.ToSlash(workspace)
	env := containedGuestEnvironment(guestRoot, nil)
	ceiling := environmentValue(t, env, "GIT_CEILING_DIRECTORIES")
	t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)
	if got := ceiling; got != path.Dir(guestRoot) {
		t.Fatalf("GIT_CEILING_DIRECTORIES=%q, want %q", got, path.Dir(guestRoot))
	}
	if got, err := version.HomeE(); err != nil || filepath.Clean(got) != filepath.Clean(workspace) {
		t.Fatalf("HomeE() = %q, %v; want workspace %q", got, err, workspace)
	}

	for _, marker := range []string{
		"AGENTS.md",
		"templates/foundation/AGENTS.md.tmpl",
		"internal/deploy/deploy.go",
	} {
		if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(marker))); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)
	if got, err := version.HomeE(); err != nil || got != "" {
		t.Fatalf("HomeE() crossed contained parent: got %q, %v", got, err)
	}

	rootEnv := containedGuestEnvironment("/", nil)
	if got := environmentValue(t, rootEnv, "GIT_CEILING_DIRECTORIES"); got != "/" {
		t.Fatalf("root ceiling=%q, want /", got)
	}
}

func TestChildEnvironmentLeavesWorkspaceDiscoverable(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	packageCWD := filepath.Join(workspace, "internal", "cli")
	for _, root := range []string{
		filepath.Join(parent, "sibling"),
		packageCWD,
	} {
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	makePrePRCIHomeFixture(t, parent)
	makePrePRCIHomeFixture(t, filepath.Join(parent, "sibling"))
	makePrePRCIHomeFixture(t, workspace)

	oldCWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(packageCWD); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldCWD) })
	t.Setenv("GSD_HOME", "")
	t.Setenv("HOME", filepath.Join(parent, "isolated-home"))
	t.Setenv("USERPROFILE", filepath.Join(parent, "isolated-home"))

	env := ChildEnvironment(workspace)
	ceiling := environmentValueLast(t, env, "GIT_CEILING_DIRECTORIES")
	t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)
	if got := ceiling; got != filepath.Dir(workspace) {
		t.Fatalf("GIT_CEILING_DIRECTORIES=%q, want %q", got, filepath.Dir(workspace))
	}
	if got, err := version.HomeE(); err != nil || filepath.Clean(got) != filepath.Clean(workspace) {
		t.Fatalf("HomeE() = %q, %v; want workspace %q", got, err, workspace)
	}
}

func environmentValue(t *testing.T, env []string, name string) string {
	t.Helper()
	for _, assignment := range env {
		key, value, found := strings.Cut(assignment, "=")
		if found && key == name {
			return value
		}
	}
	t.Fatalf("%s missing from environment", name)
	return ""
}

func environmentValueLast(t *testing.T, env []string, name string) string {
	t.Helper()
	var value string
	found := false
	for _, assignment := range env {
		key, candidate, ok := strings.Cut(assignment, "=")
		if ok && key == name {
			value = candidate
			found = true
		}
	}
	if !found {
		t.Fatalf("%s missing from environment", name)
	}
	return value
}

func makePrePRCIHomeFixture(t *testing.T, root string) {
	t.Helper()
	for _, rel := range []string{
		"templates/foundation/AGENTS.md.tmpl",
		"templates/harness-config.yaml.tmpl",
		"templates/packs/capability-pack-registry.yaml",
		"templates/backlog/registries/backlogit.registry.yaml",
		"templates/scripts/.env.local.tmpl",
		"templates/scripts/start.ps1.tmpl",
		"templates/scripts/start.sh.tmpl",
		"schemas/harness-config.schema.json",
		"schemas/harness-manifest.schema.json",
		"AGENTS.md",
		"README.md",
		".github/agents/auto-mergeinstall.agent.md",
		".github/agents/auto-tune.agent.md",
		".github/skills/workspace-discovery/SKILL.md",
		".github/skills/install-harness/SKILL.md",
		".github/skills/tune-harness/SKILL.md",
		".github/skills/verify-harness/SKILL.md",
		".github/instructions/fixture.md",
		".github/prompts/install-harness.prompt.md",
		".github/prompts/tune-harness.prompt.md",
		".github/policies/fixture.md",
		"scripts/fixture.ps1",
		"internal/deploy/deploy.go",
	} {
		filename := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWSLGuestCacheRejectsEscapingRuntimeLink(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	ws := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(ws, ".gsd")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := prepareWSLGuestCacheRoot(ws); err == nil {
		t.Fatal("WSL cache accepted a .gsd link outside the workspace")
	}
}

func TestWSLGuestCacheRejectsEscapingChildLink(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	workspace := t.TempDir()
	cacheRel := filepath.Join(
		".gsd", "runtime", "preprci-wsl-cache", guestPathID(workspace),
	)
	cacheRoot := filepath.Join(workspace, cacheRel)
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	link := filepath.Join(cacheRoot, "go-build")
	if err := os.Symlink(outside, link); err != nil {
		output, junctionErr := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput()
		if junctionErr != nil {
			t.Skipf("directory symlink and junction unavailable: symlink=%v junction=%v: %s", err, junctionErr, output)
		}
	}
	if _, err := prepareWSLGuestCacheRoot(workspace); err == nil {
		t.Fatal("WSL cache accepted a child link outside the workspace")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("WSL cache wrote through escaping child link: %v", entries)
	}
}

func TestWSLGuestCacheUsesHostRootInsteadOfSnapshot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	hostRoot := t.TempDir()
	snapshotRoot := filepath.Join(hostRoot, ".gsd", "runtime", "tmp", "snapshot")
	if err := os.MkdirAll(snapshotRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	var execution procexec.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		if slices.Contains(spec.Argv, "--cd") {
			execution = spec
		}
		return procexec.ExecResult{}, nil
	}
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: hostRoot}
	if _, err := runner.Exec(context.Background(), GuestExecSpec{
		WorkspaceRoot: snapshotRoot, Dir: ".", Env: ChildEnvironment(hostRoot), Argv: []string{"go", "test", "./..."},
	}); err != nil {
		t.Fatal(err)
	}
	hostWSLRoot, err := windowsPathToWSL(hostRoot)
	if err != nil {
		t.Fatal(err)
	}
	cacheRoot := path.Join(hostWSLRoot, ".gsd/runtime/preprci-wsl-cache", guestPathID(hostRoot))
	guestRoot := path.Join("/tmp", "gsd-ci-"+guestPathID(hostRoot))
	joined := strings.Join(execution.Argv, "\n")
	for _, want := range []string{
		"GOCACHE=" + path.Join(cacheRoot, "go-build"),
		"GIT_CEILING_DIRECTORIES=" + path.Dir(guestRoot),
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("WSL execution missing %q in %#v", want, execution.Argv)
		}
	}
	snapshotWSLRoot, err := windowsPathToWSL(snapshotRoot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(joined, snapshotWSLRoot+"/.gsd/runtime/preprci-wsl-cache") {
		t.Fatalf("WSL cache was keyed from the ephemeral snapshot: %#v", execution.Argv)
	}
}

func TestWSLGuestCleanupOutlivesCancelledExecution(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	ws := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	executionCtx, cancelExecution := context.WithCancel(context.Background())
	var cleanupContexts int
	execGuestFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		joined := strings.Join(spec.Argv, " ")
		switch {
		case slices.Contains(spec.Argv, "--cd"):
			cancelExecution()
		case strings.Contains(joined, "--exec rm -rf"):
			if executionCtx.Err() == nil {
				return procexec.ExecResult{}, nil
			}
			if ctx.Err() != nil {
				t.Fatalf("WSL cleanup inherited cancellation: %v", ctx.Err())
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("WSL cleanup context has no deadline")
			}
			cleanupContexts++
		}
		return procexec.ExecResult{}, nil
	}
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: ws}
	_, err := runner.Exec(executionCtx, GuestExecSpec{
		WorkspaceRoot: ws, Dir: ".", Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cleanupContexts != 1 {
		t.Fatalf("expected one bounded WSL cleanup, got %d", cleanupContexts)
	}
}

func TestWSLGuestSetupCancellationCleansSnapshot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	ws := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	executionCtx, cancelExecution := context.WithCancel(context.Background())
	cleanupCalls := 0
	execGuestFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		joined := strings.Join(spec.Argv, " ")
		switch {
		case slices.Contains(spec.Argv, "cp"):
			cancelExecution()
			return procexec.ExecResult{}, context.Canceled
		case strings.Contains(joined, "--exec rm -rf"):
			if executionCtx.Err() == nil {
				return procexec.ExecResult{}, nil
			}
			if ctx.Err() != nil {
				t.Fatalf("WSL setup cleanup inherited cancellation: %v", ctx.Err())
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("WSL setup cleanup context has no deadline")
			}
			cleanupCalls++
		}
		return procexec.ExecResult{}, nil
	}
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: ws}
	_, err := runner.Exec(executionCtx, GuestExecSpec{
		WorkspaceRoot: ws, Dir: ".", Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("expected setup cleanup after mkdir, got %d calls", cleanupCalls)
	}
}

func TestDockerGuestUsesVolumeCopyNotHostBind(t *testing.T) {
	ws := t.TempDir()
	module := filepath.Join(ws, "nested", "module")
	if err := os.MkdirAll(module, 0o700); err != nil {
		t.Fatal(err)
	}
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	var calls []procexec.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		calls = append(calls, spec)
		result := procexec.ExecResult{}
		if slices.Contains(spec.Argv, "inspect") {
			result.Stdout = []byte("sha256:" + strings.Repeat("d", 64) + "|golang:test|linux|amd64")
		} else if len(spec.Argv) > 1 && spec.Argv[1] == "create" {
			result.Stdout = []byte("container-id\n")
		}
		return result, nil
	}
	runner := dockerLinuxGuestRunner{executable: "docker.exe", image: "golang:test", hostRoot: ws}
	_, err := runner.Exec(context.Background(), GuestExecSpec{
		WorkspaceRoot: ws, Dir: filepath.FromSlash("nested/module"),
		Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	var copied, volumeRun, moduleDir bool
	for _, call := range calls {
		joined := strings.Join(call.Argv, " ")
		if slices.Contains(call.Argv, "cp") {
			copied = true
		}
		if slices.Contains(call.Argv, "run") && strings.Contains(joined, "type=volume") {
			volumeRun = true
		}
		if strings.Contains(joined, "type=bind") {
			t.Fatalf("host bind mount used: %q", joined)
		}
		for i := range call.Argv {
			if call.Argv[i] == "--workdir" && i+1 < len(call.Argv) &&
				call.Argv[i+1] == "/workspace/nested/module" {
				moduleDir = true
			}
		}
	}
	if !copied || !volumeRun || !moduleDir {
		argv := make([][]string, len(calls))
		for i := range calls {
			argv[i] = calls[i].Argv
		}
		t.Fatalf("Docker calls did not volume-copy and select module root: %#v", argv)
	}
}

func TestDockerGuestSetupCancellationCleansCreatedResources(t *testing.T) {
	ws := t.TempDir()
	for _, tc := range []struct {
		name          string
		cancelCommand string
		wantContainer int
		omitCreateID  bool
	}{
		{name: "container creation", cancelCommand: "create", wantContainer: 0},
		{name: "volume copy", cancelCommand: "cp", wantContainer: 1},
		{name: "volume copy without create ID", cancelCommand: "cp", wantContainer: 1, omitCreateID: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := execGuestFixedArgv
			t.Cleanup(func() { execGuestFixedArgv = original })
			executionCtx, cancelExecution := context.WithCancel(context.Background())
			volumeCleanups := 0
			containerCleanups := 0
			execGuestFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
				operation := ""
				if len(spec.Argv) > 1 {
					operation = spec.Argv[1]
				}
				if operation == "volume" && len(spec.Argv) > 2 {
					operation = "volume-" + spec.Argv[2]
				}
				switch operation {
				case tc.cancelCommand:
					cancelExecution()
					return procexec.ExecResult{}, context.Canceled
				case "image":
					return procexec.ExecResult{
						Stdout: []byte("sha256:" + strings.Repeat("e", 64) + "|golang:test|linux|amd64"),
					}, nil
				case "create":
					if !tc.omitCreateID {
						return procexec.ExecResult{Stdout: []byte("container-id\n")}, nil
					}
				case "rm":
					containerCleanups++
					assertFreshGuestCleanupContext(t, ctx)
				case "volume-rm":
					volumeCleanups++
					assertFreshGuestCleanupContext(t, ctx)
				}
				return procexec.ExecResult{}, nil
			}
			runner := dockerLinuxGuestRunner{executable: "docker.exe", image: "golang:test", hostRoot: ws}
			_, err := runner.Exec(executionCtx, GuestExecSpec{
				WorkspaceRoot: ws, Dir: ".", Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			if volumeCleanups != 1 || containerCleanups != tc.wantContainer {
				t.Fatalf("cleanup calls container=%d volume=%d want container=%d volume=1", containerCleanups, volumeCleanups, tc.wantContainer)
			}
		})
	}
}

func TestDockerGuestCleanupOutlivesCancelledExecution(t *testing.T) {
	ws := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	executionCtx, cancelExecution := context.WithCancel(context.Background())
	var cleanupCalls int
	execGuestFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		result := procexec.ExecResult{}
		switch {
		case slices.Contains(spec.Argv, "inspect"):
			result.Stdout = []byte("sha256:" + strings.Repeat("f", 64) + "|golang:test|linux|amd64")
		case len(spec.Argv) > 1 && spec.Argv[1] == "create":
			result.Stdout = []byte("container-id\n")
		case len(spec.Argv) > 1 && spec.Argv[1] == "run":
			cancelExecution()
		case len(spec.Argv) > 1 && (spec.Argv[1] == "rm" ||
			spec.Argv[1] == "volume" && len(spec.Argv) > 2 && spec.Argv[2] == "rm"):
			if ctx.Err() != nil {
				t.Fatalf("Docker cleanup inherited cancellation: %v", ctx.Err())
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("Docker cleanup context has no deadline")
			}
			cleanupCalls++
		}
		return result, nil
	}
	runner := dockerLinuxGuestRunner{executable: "docker.exe", image: "golang:test", hostRoot: ws}
	_, err := runner.Exec(executionCtx, GuestExecSpec{
		WorkspaceRoot: ws, Dir: ".", Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 2 {
		t.Fatalf("expected container and volume cleanup, got %d calls", cleanupCalls)
	}
}

func assertFreshGuestCleanupContext(t *testing.T, ctx context.Context) {
	t.Helper()
	if ctx.Err() != nil {
		t.Fatalf("cleanup inherited cancellation: %v", ctx.Err())
	}
	if _, ok := ctx.Deadline(); !ok {
		t.Fatal("cleanup context has no deadline")
	}
}

type fakeAdapter struct{ id string }

func (f fakeAdapter) ID() string { return f.id }
func (f fakeAdapter) Detect(WorkspaceProfileSummary, PrePRConfig, string) []AdapterTarget {
	return []AdapterTarget{{AdapterID: f.id, ModuleRootRel: "."}}
}
func (f fakeAdapter) RunHostChecks(context.Context, AdapterTarget, CheckRequest) (AdapterReport, error) {
	return AdapterReport{}, nil
}
func (f fakeAdapter) RunIsolatedLinuxChecks(context.Context, GuestRunner, AdapterTarget, CheckRequest) (AdapterReport, error) {
	return AdapterReport{}, nil
}
