package version

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestVersionAndHome(t *testing.T) {
	if Version != "1.6.0" {
		t.Fatalf("expected Version 1.6.0, got %s", Version)
	}
	h := Home()
	if h == "" {
		t.Fatal("Home() returned empty string")
	}
	if _, err := os.Stat(filepath.Join(h, "templates")); err != nil {
		t.Fatalf("expected templates/ under Home() %s: %v", h, err)
	}
	if _, err := os.Stat(filepath.Join(h, "schemas")); err != nil {
		t.Fatalf("expected schemas/ under Home() %s: %v", h, err)
	}
}

func TestCollectVersionSitesParity(t *testing.T) {
	h := Home()
	sites := CollectVersionSites(h, Version)
	if len(sites) == 0 {
		t.Fatal("expected non-empty version sites")
	}
	for site, ver := range sites {
		if ver != Version {
			t.Errorf("version mismatch at %s: got %q, want %q", site, ver, Version)
		}
	}
}

func TestFormatUpdateStatus(t *testing.T) {
	// Marker: 236.001-T:TestFormatUpdateStatus
	tests := []struct {
		name       string
		currentVer string
		latestTag  string
		want       string
	}{
		{
			name:       "newer release lowercase v",
			currentVer: "1.6.0",
			latestTag:  "v1.7.0",
			want:       "Update available: v1.7.0 (run 'gsd update' to upgrade)",
		},
		{
			name:       "newer release uppercase V",
			currentVer: "1.6.0",
			latestTag:  "V1.7.0",
			want:       "Update available: v1.7.0 (run 'gsd update' to upgrade)",
		},
		{
			name:       "newer release no prefix",
			currentVer: "1.6.0",
			latestTag:  "1.6.1",
			want:       "Update available: v1.6.1 (run 'gsd update' to upgrade)",
		},
		{
			name:       "prerelease upgraded to stable",
			currentVer: "1.6.0-rc.1",
			latestTag:  "v1.6.0",
			want:       "Update available: v1.6.0 (run 'gsd update' to upgrade)",
		},
		{
			name:       "same version lowercase v",
			currentVer: "1.6.0",
			latestTag:  "v1.6.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "same version uppercase V",
			currentVer: "1.6.0",
			latestTag:  "V1.6.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "same version no prefix",
			currentVer: "1.6.0",
			latestTag:  "1.6.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "older stable release",
			currentVer: "1.6.0",
			latestTag:  "v1.5.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "older prerelease",
			currentVer: "1.6.0",
			latestTag:  "v1.6.0-rc.1",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "running prerelease newer than latest stable",
			currentVer: "1.7.0-rc.1",
			latestTag:  "v1.6.0",
			want:       "No newer release available (running prerelease v1.7.0-rc.1; latest release v1.6.0).",
		},
		{
			name:       "running prerelease equal to latest prerelease",
			currentVer: "1.6.0-rc.1",
			latestTag:  "v1.6.0-rc.1",
			want:       "No newer release available (running prerelease v1.6.0-rc.1; latest release v1.6.0-rc.1).",
		},
		{
			name:       "running stable with hyphenated build metadata",
			currentVer: "1.6.0+build-1",
			latestTag:  "v1.6.0",
			want:       "You are on the current stable version (v1.6.0+build-1).",
		},
		{
			name:       "empty latest tag",
			currentVer: "1.6.0",
			latestTag:  "",
			want:       "",
		},
		{
			name:       "empty current version",
			currentVer: "",
			latestTag:  "v1.7.0",
			want:       "",
		},
		{
			name:       "invalid latest tag",
			currentVer: "1.6.0",
			latestTag:  "invalid",
			want:       "",
		},
		{
			name:       "invalid semver v1.x",
			currentVer: "1.6.0",
			latestTag:  "v1.x",
			want:       "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatUpdateStatus(tc.currentVer, tc.latestTag)
			if got != tc.want {
				t.Fatalf("FormatUpdateStatus(%q, %q) = %q, want %q", tc.currentVer, tc.latestTag, got, tc.want)
			}
		})
	}
}

func TestResolveWorkspaceArchivePrefersBin(t *testing.T) {
	const marker = "244.004-T:TestResolveWorkspaceArchivePrefersBin"
	root := t.TempDir()
	binArchive := writeTestArchive(t, filepath.Join(root, ".bin"), "bin")
	_ = writeTestArchive(t, filepath.Join(root, ".gsd"), "gsd")

	got, err := bundle.ResolveWorkspaceArchiveForVersion(root, "")
	if err != nil {
		t.Fatalf("%s: ResolveWorkspaceArchiveForVersion: %v", marker, err)
	}
	if got != binArchive {
		t.Fatalf("%s: resolved %q, want .bin archive %q", marker, got, binArchive)
	}
}

func TestResolveWorkspaceArchiveDoesNotFallbackFromCorruptBin(t *testing.T) {
	const marker = "244.004-T:TestResolveWorkspaceArchiveDoesNotFallbackFromCorruptBin"
	root := t.TempDir()
	binDir := filepath.Join(root, ".bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, bundle.RuntimeManifestFilename), []byte(`{"schema_version":"9.9.9"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = writeTestArchive(t, filepath.Join(root, ".gsd"), "gsd")

	_, err := bundle.ResolveWorkspaceArchiveForVersion(root, Version)
	if !errors.Is(err, bundle.ErrRuntimeManifestInvalid) {
		t.Fatalf("%s: corrupt .bin error = %v, want ErrRuntimeManifestInvalid", marker, err)
	}
}

func TestResolveWorkspaceArchiveRejectsNonDirectoryBin(t *testing.T) {
	const marker = "244.004-T:TestResolveWorkspaceArchiveRejectsNonDirectoryBin"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".bin"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := bundle.ResolveWorkspaceArchiveForVersion(root, "")
	if !errors.Is(err, safefs.ErrPathEscape) {
		t.Fatalf("%s: .bin error = %v, want ErrPathEscape", marker, err)
	}
}

func TestResolveWorkspaceArchiveRejectsNonDirectoryGSD(t *testing.T) {
	const marker = "244.004-T:TestResolveWorkspaceArchiveRejectsNonDirectoryGSD"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gsd"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := bundle.ResolveWorkspaceArchiveForVersion(root, "")
	if !errors.Is(err, safefs.ErrPathEscape) {
		t.Fatalf("%s: .gsd error = %v, want ErrPathEscape", marker, err)
	}
}

func TestResolveWorkspaceArchiveDoesNotFallbackFromVersionMismatch(t *testing.T) {
	const marker = "244.004-T:TestResolveWorkspaceArchiveDoesNotFallbackFromVersionMismatch"
	root := t.TempDir()
	binDir := filepath.Join(root, ".bin")
	archivePath := writeTestArchive(t, binDir, "bin")
	manifest := bundle.RuntimeManifest{
		SchemaVersion:    bundle.RuntimeManifestSchemaVersion,
		ActiveVersion:    "1.5.0",
		ReleaseTag:       "1.5.0",
		ExecutablePath:   "gsd.exe",
		ExecutableSHA256: strings.Repeat("a", 64),
		BundlePath:       filepath.Base(archivePath),
		BundleSHA256:     strings.Repeat("b", 64),
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, bundle.RuntimeManifestFilename), manifestRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = writeTestArchive(t, filepath.Join(root, ".gsd"), "gsd")

	_, err = bundle.ResolveWorkspaceArchiveForVersion(root, Version)
	if !errors.Is(err, bundle.ErrBundleVersionMismatch) {
		t.Fatalf("%s: mismatched .bin error = %v, want ErrBundleVersionMismatch", marker, err)
	}
}

func TestBundleOpenPrefersBinWithoutFallingBackFromCorruption(t *testing.T) {
	const marker = "244.004-T:TestBundleOpenPrefersBinWithoutFallingBackFromCorruption"
	root := t.TempDir()
	_ = writeTestArchive(t, filepath.Join(root, ".bin"), "bin")
	_ = writeTestArchive(t, filepath.Join(root, ".gsd"), "gsd")

	b, err := bundle.Open(root)
	if err != nil {
		t.Fatalf("%s: bundle.Open: %v", marker, err)
	}
	defer func() { _ = b.Close() }()
	got, err := b.ReadFile("selected.txt")
	if err != nil {
		t.Fatalf("%s: ReadFile: %v", marker, err)
	}
	if string(got) != "bin" {
		t.Fatalf("%s: selected archive payload = %q, want bin", marker, got)
	}

	if err := os.WriteFile(filepath.Join(root, ".bin", bundle.RuntimeManifestFilename), []byte(`{"schema_version":"9.9.9"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = bundle.Open(root)
	if !errors.Is(err, bundle.ErrRuntimeManifestInvalid) {
		t.Fatalf("%s: corrupt .bin open error = %v, want ErrRuntimeManifestInvalid", marker, err)
	}
}

func TestBundleOpenRejectsSymlinkedSubdir(t *testing.T) {
	const marker = "244.004-T:TestBundleOpenRejectsSymlinkedSubdir"
	root := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, ".bin")); err != nil {
		t.Skipf("%s: symlink unavailable: %v", marker, err)
	}

	_, err := bundle.Open(root)
	if !errors.Is(err, safefs.ErrPathEscape) {
		t.Fatalf("%s: symlinked .bin error = %v, want ErrPathEscape", marker, err)
	}
}

func TestHomeEMissesWithoutCandidate(t *testing.T) {
	const marker = "244.004-T:TestHomeEMissesWithoutCandidate"
	root := t.TempDir()
	isolateHomeLookup(t, root)

	got, err := HomeE()
	if err != nil {
		t.Fatalf("%s: HomeE: %v", marker, err)
	}
	if got != "" {
		t.Fatalf("%s: HomeE() = %q, want empty miss", marker, got)
	}
}

func TestHomeEDoesNotTreatOrdinaryTargetMarkersAsSource(t *testing.T) {
	root := t.TempDir()
	isolateHomeLookup(t, root)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	for _, rel := range []string{
		"templates/harness-config.yaml.tmpl",
		"schemas/harness-config.schema.json",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := HomeE()
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("HomeE() = %q, want no ordinary marker-only source", got)
	}
}

func TestHomeEPrefersExactInstalledArchive(t *testing.T) {
	source := t.TempDir()
	makeGSDHome(t, source)
	for _, tc := range []struct {
		name       string
		sourceTree bool
		inBin      bool
	}{
		{name: "installed workspace"},
		{name: "source checkout with installed archive", sourceTree: true},
		{name: "directory beside executable", inBin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			if tc.sourceTree {
				makeGSDHome(t, ws)
			}
			bin := filepath.Join(ws, ".bin")
			want := filepath.Join(bin, bundle.VersionedBundleFilename(Version))
			if _, err := bundle.BuildZip(source, want); err != nil {
				t.Fatal(err)
			}
			cwd := ws
			if tc.inBin {
				cwd = bin
			}
			isolateHomeLookup(t, cwd)
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(ws))
			if got, err := HomeE(); err != nil || got != want {
				t.Fatalf("HomeE() = %q, %v; want exact archive %q", got, err, want)
			}
		})
	}
}

func TestHomeEFallsBackToUnpackedCheckout(t *testing.T) {
	root := t.TempDir()
	makeGSDHome(t, root)
	legacy := filepath.Join(root, ".gsd", bundle.VersionedBundleFilename(Version))
	if _, err := bundle.BuildZip(root, legacy); err != nil {
		t.Fatal(err)
	}
	isolateHomeLookup(t, root)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	if got, err := HomeE(); err != nil || got != root {
		t.Fatalf("HomeE() = %q, %v; want unpacked checkout %q", got, err, root)
	}
}

func TestHomeERejectsInvalidExplicitDirectory(t *testing.T) {
	const marker = "244.004-T:TestHomeERejectsInvalidExplicitDirectory"
	root := t.TempDir()
	isolateHomeLookup(t, root)
	invalid := filepath.Join(root, "invalid-home")
	if err := os.MkdirAll(invalid, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", invalid)

	_, err := HomeE()
	if err == nil || !strings.Contains(err.Error(), "invalid GSD_HOME") {
		t.Fatalf("%s: invalid GSD_HOME error = %v", marker, err)
	}
}

func TestHomeEUsesTrustedSourceDespiteUnboundBinAlias(t *testing.T) {
	const marker = "251-S:TestHomeEUsesTrustedSourceDespiteUnboundBinAlias"
	root := t.TempDir()
	makeGSDHome(t, root)
	_ = writeTestArchive(t, filepath.Join(root, ".bin"), "legacy")
	cwd := filepath.Join(root, "nested")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	isolateHomeLookup(t, cwd)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))

	got, err := HomeE()
	if err != nil {
		t.Fatalf("%s: HomeE: %v", marker, err)
	}
	if got != root {
		t.Fatalf("%s: HomeE() = %q, want trusted source %q", marker, got, root)
	}
}

func TestHomeEHonorsGitCeilingDirectories(t *testing.T) {
	const marker = "244.004-T:TestHomeEHonorsGitCeilingDirectories"
	parent := t.TempDir()
	makeGSDHome(t, parent)
	ceiling := filepath.Join(parent, "proof-scratch", "long ceiling")
	cwd := filepath.Join(ceiling, "nested")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	isolateHomeLookup(t, cwd)
	t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)

	got, err := HomeE()
	if err != nil {
		t.Fatalf("%s: HomeE: %v", marker, err)
	}
	if got != "" {
		t.Fatalf("%s: HomeE crossed ceiling and returned %q", marker, got)
	}
}

func TestHomeEHonorsGitCeilingShortPath(t *testing.T) {
	const marker = "244.004-T:TestHomeEHonorsGitCeilingShortPath"
	if runtime.GOOS != "windows" {
		t.Skip("Windows 8.3 path test")
	}
	parent := t.TempDir()
	makeGSDHome(t, parent)
	ceiling := filepath.Join(parent, "proof scratch with deliberately long ceiling")
	cwd := filepath.Join(ceiling, "nested directory with long name")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	shortCwd, err := windowsShortPath(cwd)
	if err != nil {
		t.Skipf("%s: short path unavailable: %v", marker, err)
	}
	if strings.EqualFold(shortCwd, cwd) {
		t.Skipf("%s: filesystem did not produce an 8.3 alias", marker)
	}
	isolateHomeLookup(t, shortCwd)
	t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)

	got, err := HomeE()
	if err != nil {
		t.Fatalf("%s: HomeE: %v", marker, err)
	}
	if got != "" {
		t.Fatalf("%s: HomeE crossed short-path ceiling and returned %q", marker, got)
	}
}

func TestHomeESourceHasNoRuntimeCaller(t *testing.T) {
	const marker = "244.004-T:TestHomeESourceHasNoRuntimeCaller"
	raw, err := os.ReadFile("version.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "runtime.Caller") {
		t.Fatalf("%s: version.go still contains runtime.Caller", marker)
	}
}

func writeTestArchive(t *testing.T, dir, selected string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(dir, bundle.DefaultBundleFilename)
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("selected.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(selected)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return archivePath
}

func makeGSDHome(t *testing.T, root string) {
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
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func isolateHomeLookup(t *testing.T, cwd string) {
	t.Helper()
	oldCwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldCwd)
	})
	home := filepath.Join(cwd, "isolated-user-home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CEILING_DIRECTORIES", cwd)
}

func windowsShortPath(path string) (string, error) {
	cmd := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-Command",
		`$fso = New-Object -ComObject Scripting.FileSystemObject; $fso.GetFolder($env:GSD_U4_SHORT_PATH_INPUT).ShortPath`,
	)
	cmd.Env = append(os.Environ(), "GSD_U4_SHORT_PATH_INPUT="+path)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.Trim(strings.TrimSpace(string(out)), `"`), nil
}
