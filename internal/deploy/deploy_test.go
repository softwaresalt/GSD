package deploy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/version"
)

func TestRunInstallFromZipBundle(t *testing.T) {
	repoRoot := version.Home()
	isolatedInstallDir := t.TempDir()
	zipPath := filepath.Join(isolatedInstallDir, bundle.DefaultBundleFilename)
	if _, err := bundle.BuildZip(repoRoot, zipPath); err != nil {
		t.Fatalf("BuildZip failed: %v", err)
	}

	targetWs := t.TempDir()
	var registeredTarget, registeredHome string
	var out, errBuf bytes.Buffer

	rep, code := RunInstall(InstallOptions{
		Workspace: targetWs,
		Preset:    "full",
		Register:  "copilot-cli",
		HomePath:  zipPath,
		RegisterFn: func(reg, home string, _, _ io.Writer) int {
			registeredTarget = reg
			registeredHome = home
			return 0
		},
	}, &out, &errBuf)
	if code != ExitOK || rep == nil {
		t.Fatalf("RunInstall failed: code=%d err=%s out=%s", code, errBuf.String(), out.String())
	}
	if registeredTarget != "copilot-cli" || registeredHome != zipPath {
		t.Fatalf("expected RegisterFn called with copilot-cli and %s, got %s / %s", zipPath, registeredTarget, registeredHome)
	}
	if len(rep.SelectedPacks) != 3 {
		t.Fatalf("expected 3 default external packs for full preset, got %v", rep.SelectedPacks)
	}

	cfgBytes, err := os.ReadFile(filepath.Join(targetWs, ".gsd", "config.yaml"))
	if err != nil {
		t.Fatalf("expected .gsd/config.yaml written: %v", err)
	}
	cfgText := string(cfgBytes)
	if !strings.Contains(cfgText, `schema_version: "1.3.0"`) || !strings.Contains(cfgText, "preset: full") || !strings.Contains(cfgText, "- backlogit") {
		t.Fatalf("unexpected config.yaml content:\n%s", cfgText)
	}

	// Second run without --force should back up existing config.yaml and not overwrite
	out.Reset()
	errBuf.Reset()
	_, code2 := RunInstall(InstallOptions{
		Workspace: targetWs,
		Preset:    "starter",
		Register:  "none",
		HomePath:  zipPath,
	}, &out, &errBuf)
	if code2 != ExitOK {
		t.Fatalf("second RunInstall failed: code=%d err=%s", code2, errBuf.String())
	}
	cfgBytesAfter, _ := os.ReadFile(filepath.Join(targetWs, ".gsd", "config.yaml"))
	if !strings.Contains(string(cfgBytesAfter), "preset: full") {
		t.Fatalf("expected config.yaml preserved without --force, got:\n%s", string(cfgBytesAfter))
	}

	// Unknown pack should fail closed with ExitScaffold (4)
	out.Reset()
	errBuf.Reset()
	_, codeBad := RunInstall(InstallOptions{
		Workspace: targetWs,
		Preset:    "standard",
		Packs:     "nonexistent-pack-xyz",
		Register:  "none",
		HomePath:  zipPath,
	}, &out, &errBuf)
	if codeBad != ExitScaffold {
		t.Fatalf("expected ExitScaffold (%d) on unknown pack, got %d", ExitScaffold, codeBad)
	}
}

func buildPrebuiltReleaseFixture(t *testing.T, ver string) (dir string, zipPath string, zipBytes []byte, exeBytes []byte, zipSHA string, exeSHA string, sumsText string) {
	t.Helper()
	repoRoot := version.Home()
	dir = t.TempDir()
	verZipName := bundle.VersionedBundleFilename(ver)
	zipPath = filepath.Join(dir, verZipName)
	if _, err := bundle.BuildZip(repoRoot, zipPath); err != nil {
		t.Fatalf("BuildZip(%s) failed: %v", ver, err)
	}
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, bundle.DefaultBundleFilename), zipBytes, 0o644)
	exeBytes = fakePlatformExecutableBytes(runtime.GOOS)
	copy(exeBytes[64:], []byte("gsd-release-"+ver))
	binAssetName := platformReleaseAssetName()
	if err := os.WriteFile(filepath.Join(dir, binAssetName), exeBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	zSum := sha256.Sum256(zipBytes)
	zipSHA = hex.EncodeToString(zSum[:])
	eSum := sha256.Sum256(exeBytes)
	exeSHA = hex.EncodeToString(eSum[:])
	sumsText = fmt.Sprintf("%s  %s\n%s  %s\n%s  %s\n", zipSHA, verZipName, zipSHA, bundle.DefaultBundleFilename, exeSHA, binAssetName)
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sumsText), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, zipPath, zipBytes, exeBytes, zipSHA, exeSHA, sumsText
}

func TestRunUpdateProducesTwoFileInstall(t *testing.T) {
	srcDir, _, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, "1.6.0")
	targetDir := t.TempDir()
	var out, errBuf bytes.Buffer

	rep, code := RunUpdate(UpdateOptions{
		TargetDir: targetDir,
		SourceDir: srcDir,
		Register:  "none",
	}, &out, &errBuf)
	if code != 0 || rep == nil {
		t.Fatalf("RunUpdate failed: code=%d err=%s", code, errBuf.String())
	}
	if _, err := os.Stat(rep.BinaryPath); err != nil {
		t.Fatalf("expected binary installed at %s: %v", rep.BinaryPath, err)
	}
	if _, err := os.Stat(rep.BundlePath); err != nil {
		t.Fatalf("expected zip bundle installed at %s: %v", rep.BundlePath, err)
	}
}

func TestLoadEnvLocalAndInstallEdgeCases(t *testing.T) {
	ws := t.TempDir()
	envLocal := filepath.Join(ws, ".env.local")
	_ = os.WriteFile(envLocal, []byte("# comment\nGSD_TEST_ENV_ONE=\"quoted_val\"\nGSD_TEST_ENV_TWO='single_quoted'\n"), 0o644)
	_ = os.Unsetenv("GSD_TEST_ENV_ONE")
	_ = os.Unsetenv("GSD_TEST_ENV_TWO")
	t.Cleanup(func() {
		_ = os.Unsetenv("GSD_TEST_ENV_ONE")
		_ = os.Unsetenv("GSD_TEST_ENV_TWO")
	})

	LoadEnvLocal(ws)
	if os.Getenv("GSD_TEST_ENV_ONE") != "quoted_val" || os.Getenv("GSD_TEST_ENV_TWO") != "single_quoted" {
		t.Fatalf("unexpected env values: %q / %q", os.Getenv("GSD_TEST_ENV_ONE"), os.Getenv("GSD_TEST_ENV_TWO"))
	}

	repoRoot := version.Home()
	var out, errBuf bytes.Buffer

	// Invalid preset and invalid register fail preflight
	if _, code := RunInstall(InstallOptions{Workspace: ws, Preset: "invalid"}, &out, &errBuf); code != ExitPreflight {
		t.Fatalf("expected ExitPreflight for invalid preset, got %d", code)
	}
	if _, code := RunInstall(InstallOptions{Workspace: ws, Preset: "starter", Register: "invalid"}, &out, &errBuf); code != ExitPreflight {
		t.Fatalf("expected ExitPreflight for invalid register, got %d", code)
	}

	// Interactive mode with --packs all and --force overwrite
	out.Reset()
	errBuf.Reset()
	rep, code := RunInstall(InstallOptions{
		Workspace:   ws,
		Preset:      "standard",
		Packs:       "all",
		Register:    "none",
		HomePath:    repoRoot,
		Interactive: true,
		Force:       true,
		Stdin:       strings.NewReader("y\nn\ny\n"),
	}, &out, &errBuf)
	if code != ExitOK || rep == nil || len(rep.SelectedPacks) != 3 {
		t.Fatalf("expected --packs all to select exactly the 3 external packs, got code=%d rep=%+v", code, rep)
	}
	for _, want := range []string{"agent-engram", "backlogit", "kbdb"} {
		found := false
		for _, p := range rep.SelectedPacks {
			found = found || p == want
		}
		if !found {
			t.Fatalf("--packs all missing %s: %v", want, rep.SelectedPacks)
		}
	}

	// Legacy graphtor-docs normalizes to kbdb with a LEGACY_PACK_ALIAS warning
	out.Reset()
	errBuf.Reset()
	repL, codeL := RunInstall(InstallOptions{
		Workspace: ws,
		Preset:    "standard",
		Packs:     "backlogit,graphtor-docs",
		Register:  "none",
		HomePath:  repoRoot,
		Force:     true,
	}, &out, &errBuf)
	if codeL != ExitOK || repL == nil || len(repL.SelectedPacks) != 2 || repL.SelectedPacks[0] != "backlogit" || repL.SelectedPacks[1] != "kbdb" {
		t.Fatalf("expected legacy alias to select [backlogit kbdb], got code=%d rep=%+v err=%s", codeL, repL, errBuf.String())
	}
	if !strings.Contains(out.String()+errBuf.String(), "LEGACY_PACK_ALIAS") {
		t.Fatalf("expected LEGACY_PACK_ALIAS warning, out=%s err=%s", out.String(), errBuf.String())
	}

	// Folded core packs are skipped with a FOLDED_CORE_PACK warning, not ExitScaffold
	out.Reset()
	errBuf.Reset()
	repF, codeF := RunInstall(InstallOptions{
		Workspace: ws,
		Preset:    "standard",
		Packs:     "backlogit,strict-safety,continuous-learning",
		Register:  "none",
		HomePath:  repoRoot,
		Force:     true,
	}, &out, &errBuf)
	if codeF != ExitOK || repF == nil || len(repF.SelectedPacks) != 1 || repF.SelectedPacks[0] != "backlogit" {
		t.Fatalf("expected folded packs skipped leaving [backlogit], got code=%d rep=%+v err=%s", codeF, repF, errBuf.String())
	}
	if !strings.Contains(out.String()+errBuf.String(), "FOLDED_CORE_PACK: strict-safety") {
		t.Fatalf("expected FOLDED_CORE_PACK warning, out=%s err=%s", out.String(), errBuf.String())
	}

	// standard and starter presets select no packs by default
	for _, preset := range []string{"starter", "standard"} {
		out.Reset()
		errBuf.Reset()
		repP, codeP := RunInstall(InstallOptions{Workspace: t.TempDir(), Preset: preset, Register: "none", HomePath: repoRoot}, &out, &errBuf)
		if codeP != ExitOK || repP == nil || len(repP.SelectedPacks) != 0 {
			t.Fatalf("%s: expected no default packs, got code=%d rep=%+v", preset, codeP, repP)
		}
		if strings.Contains(out.String()+errBuf.String(), "Could not enumerate") {
			t.Fatalf("%s: unexpected enumeration warning: %s", preset, out.String()+errBuf.String())
		}
	}

	// isFoldedCorePack delegates to the verifier's folded set
	if !isFoldedCorePack("adversarial-review") || isFoldedCorePack("backlogit") {
		t.Fatal("isFoldedCorePack misclassified")
	}

	// Explicit packs with retired agent-intercom skipped
	out.Reset()
	errBuf.Reset()
	rep2, code2 := RunInstall(InstallOptions{
		Workspace: ws,
		Preset:    "standard",
		Packs:     "backlogit,agent-intercom",
		Register:  "none",
		HomePath:  repoRoot,
		Force:     true,
	}, &out, &errBuf)
	if code2 != ExitOK || len(rep2.SelectedPacks) != 1 || rep2.SelectedPacks[0] != "backlogit" {
		t.Fatalf("expected retired pack skipped leaving [backlogit], got code=%d packs=%v", code2, rep2.SelectedPacks)
	}

	// DryRun mode does not mutate a fresh workspace
	dryWs := t.TempDir()
	out.Reset()
	errBuf.Reset()
	repDry, codeDry := RunInstall(InstallOptions{
		Workspace: dryWs,
		Preset:    "starter",
		Register:  "copilot-cli",
		HomePath:  repoRoot,
		DryRun:    true,
	}, &out, &errBuf)
	if codeDry != ExitOK || repDry == nil || !repDry.DryRun {
		t.Fatalf("expected DryRun success, got code=%d", codeDry)
	}
	if _, err := os.Stat(filepath.Join(dryWs, ".gsd", "config.yaml")); err == nil {
		t.Fatalf("expected no config.yaml written in DryRun")
	}
}

func TestRunUpdateFromReleaseServerAndDryRun(t *testing.T) {
	_, _, zipBytes, exeBytes, _, _, sumsText := buildPrebuiltReleaseFixture(t, "1.7.0")
	verZipName := bundle.VersionedBundleFilename("1.7.0")
	binAssetName := platformReleaseAssetName()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Location", "/releases/tag/v1.7.0")
			w.WriteHeader(http.StatusFound)
		case "/releases/download/v1.7.0/SHA256SUMS":
			_, _ = w.Write([]byte(sumsText))
		case "/releases/download/v1.7.0/" + verZipName:
			_, _ = w.Write(zipBytes)
		case "/releases/download/v1.7.0/" + binAssetName:
			_, _ = w.Write(exeBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	targetDir := t.TempDir()
	var out, errBuf bytes.Buffer

	// DryRun update
	repDry, codeDry := RunUpdate(UpdateOptions{
		TargetDir:  targetDir,
		ReleaseURL: srv.URL + "/releases/latest/download",
		Register:   "none",
		DryRun:     true,
	}, &out, &errBuf)
	if codeDry != 0 || repDry == nil || !repDry.DryRun {
		t.Fatalf("expected DryRun update to succeed, got code=%d", codeDry)
	}

	// Live HTTP release download update
	out.Reset()
	errBuf.Reset()
	var regCalled bool
	rep, code := RunUpdate(UpdateOptions{
		TargetDir:  targetDir,
		ReleaseURL: srv.URL + "/releases/latest/download",
		Register:   "copilot-cli",
		RegisterFn: func(reg, home string, _, _ io.Writer) int {
			regCalled = true
			return 0
		},
	}, &out, &errBuf)
	if code != 0 || rep == nil || !regCalled {
		t.Fatalf("expected live release update to succeed and register, got code=%d err=%s", code, errBuf.String())
	}
	if _, err := os.Stat(rep.BundlePath); err != nil {
		t.Fatalf("expected downloaded bundle at %s: %v", rep.BundlePath, err)
	}
}

func TestRunInstallWorkspaceLocalRuntimeAndGitignore(t *testing.T) {
	// 1. ValidateRuntimeManifest rejects missing/unknown schema_version, non-semver, path traversal, and non-64-hex digests.
	validSHA := strings.Repeat("a", 64)
	validRM := RuntimeManifest{
		SchemaVersion:    RuntimeManifestSchemaVersion,
		ActiveVersion:    "1.6.0",
		ReleaseTag:       "v1.6.0",
		ExecutablePath:   platformExecutableName(),
		ExecutableSHA256: validSHA,
		BundlePath:       "gsd-assets-v1.6.0.zip",
		BundleSHA256:     validSHA,
		InstalledBundles: []InstalledBundleRecord{
			{Version: "1.6.0", Path: "gsd-assets-v1.6.0.zip", SHA256: validSHA, InstalledAtUTC: "2026-11-01T00:00:00Z"},
		},
		UpdatedAtUTC: "2026-11-01T00:00:00Z",
	}
	if err := ValidateRuntimeManifest(validRM); err != nil {
		t.Fatalf("227.002-T:TestRunInstallWorkspaceLocalRuntimeAndGitignore: ValidateRuntimeManifest rejected valid manifest: %v", err)
	}
	badSchema := validRM
	badSchema.SchemaVersion = "9.9.9"
	if err := ValidateRuntimeManifest(badSchema); err == nil {
		t.Fatal("expected ValidateRuntimeManifest to reject unknown schema_version")
	}
	badPath := validRM
	badPath.BundlePath = "../escape.zip"
	if err := ValidateRuntimeManifest(badPath); err == nil {
		t.Fatal("expected ValidateRuntimeManifest to reject path traversal")
	}
	badSHA := validRM
	badSHA.BundleSHA256 = "short"
	if err := ValidateRuntimeManifest(badSHA); err == nil {
		t.Fatal("expected ValidateRuntimeManifest to reject invalid sha256")
	}

	// 2. RunInstall provisions <targetWs>/.gsd/gsd(.exe), gsd-assets-v<ver>.zip, gsd-assets.zip, runtime-manifest.json, and .gitignore rules.
	repoRoot := version.Home()
	srcDir := t.TempDir()
	ver := bundle.NormalizeSemver(version.Version)
	verZipName := bundle.VersionedBundleFilename(ver)
	zipPath := filepath.Join(srcDir, verZipName)
	if _, err := bundle.BuildZip(repoRoot, zipPath); err != nil {
		t.Fatalf("BuildZip failed: %v", err)
	}

	targetWs := t.TempDir()
	_ = os.Unsetenv("COPILOT_HOME")
	_ = os.Unsetenv("CLAUDE_CONFIG_DIR")
	_ = os.Unsetenv("CODEX_HOME")

	var gotCopilotHome, gotClaudeDir, gotCodexHome string
	var out, errBuf bytes.Buffer
	rep, code := RunInstall(InstallOptions{
		Workspace: targetWs,
		Preset:    "standard",
		Register:  "copilot-cli",
		HomePath:  zipPath,
		RegisterFn: func(reg, home string, _, _ io.Writer) int {
			gotCopilotHome = os.Getenv("COPILOT_HOME")
			gotClaudeDir = os.Getenv("CLAUDE_CONFIG_DIR")
			gotCodexHome = os.Getenv("CODEX_HOME")
			return 0
		},
	}, &out, &errBuf)
	if code != ExitOK || rep == nil {
		t.Fatalf("RunInstall failed: code=%d err=%s", code, errBuf.String())
	}

	if gotCopilotHome != filepath.Join(targetWs, ".copilot") ||
		gotClaudeDir != filepath.Join(targetWs, ".claude") ||
		gotCodexHome != filepath.Join(targetWs, ".codex") {
		t.Fatalf("expected registration env confined to targetWs, got COPILOT_HOME=%q CLAUDE_CONFIG_DIR=%q CODEX_HOME=%q", gotCopilotHome, gotClaudeDir, gotCodexHome)
	}

	gsdDir := filepath.Join(targetWs, ".gsd")
	for _, wantFile := range []string{
		platformExecutableName(),
		verZipName,
		bundle.DefaultBundleFilename,
		bundle.RuntimeManifestFilename,
		"config.yaml",
	} {
		if _, err := os.Stat(filepath.Join(gsdDir, wantFile)); err != nil {
			t.Fatalf("expected %s provisioned in %s: %v", wantFile, gsdDir, err)
		}
	}

	rm, err := ReadRuntimeManifest(gsdDir)
	if err != nil {
		t.Fatalf("ReadRuntimeManifest failed: %v", err)
	}
	if rm.ActiveVersion != ver || rm.BundlePath != verZipName {
		t.Fatalf("unexpected RuntimeManifest: %+v", rm)
	}

	giRaw, err := os.ReadFile(filepath.Join(targetWs, ".gitignore"))
	if err != nil {
		t.Fatalf("expected .gitignore written: %v", err)
	}
	giText := string(giRaw)
	for _, rule := range []string{"# gsd-runtime-ignore", ".gsd/gsd", ".gsd/gsd.exe", ".gsd/*.zip", ".gsd/runtime-manifest.json", ".gsd/activation-intent.json"} {
		if !strings.Contains(giText, rule) {
			t.Fatalf(".gitignore missing %q:\n%s", rule, giText)
		}
	}
}

func fakePlatformExecutableBytes(goos string) []byte {
	buf := make([]byte, 4096)
	switch goos {
	case "windows":
		buf[0] = 'M'
		buf[1] = 'Z'
	case "darwin":
		buf[0] = 0xcf
		buf[1] = 0xfa
		buf[2] = 0xed
		buf[3] = 0xfe
	default:
		buf[0] = 0x7f
		buf[1] = 'E'
		buf[2] = 'L'
		buf[3] = 'F'
	}
	return buf
}

func TestRunUpdateImmutableTagAndMandatoryChecksumValidation(t *testing.T) {
	// (a) copyFile(p, p) returns ErrSameSourceAndDestination
	tmpF := filepath.Join(t.TempDir(), "same.txt")
	if err := os.WriteFile(tmpF, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(tmpF, tmpF, 0o644); !errors.Is(err, ErrSameSourceAndDestination) {
		t.Fatalf("227.003-T:TestRunUpdateImmutableTagAndMandatoryChecksumValidation: copyFile(p, p) = %v, want ErrSameSourceAndDestination", err)
	}

	// (b) ValidateExecutableHeader checks magic bytes for windows, linux, darwin
	for _, goos := range []string{"windows", "linux", "darwin"} {
		p := filepath.Join(t.TempDir(), "bin-"+goos)
		if err := os.WriteFile(p, fakePlatformExecutableBytes(goos), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := ValidateExecutableHeader(p, goos); err != nil {
			t.Fatalf("ValidateExecutableHeader(%s) failed: %v", goos, err)
		}
	}
	badBin := filepath.Join(t.TempDir(), "bad-bin")
	_ = os.WriteFile(badBin, []byte("not-an-executable"), 0o755)
	if err := ValidateExecutableHeader(badBin, "windows"); !errors.Is(err, ErrInvalidExecutableImage) {
		t.Fatalf("expected ErrInvalidExecutableImage, got %v", err)
	}

	// (c) Unpacked SourceDir without a pre-built .zip fails closed with ErrPrebuiltBundleRequired
	unpackedSrc := t.TempDir()
	_ = os.MkdirAll(filepath.Join(unpackedSrc, "templates"), 0o755)
	_ = os.WriteFile(filepath.Join(unpackedSrc, "templates", "harness-config.yaml.tmpl"), []byte("x"), 0o644)
	var out, errBuf bytes.Buffer
	_, codeUnpacked := RunUpdate(UpdateOptions{
		TargetDir: t.TempDir(),
		SourceDir: unpackedSrc,
		Register:  "none",
	}, &out, &errBuf)
	if codeUnpacked == 0 || !strings.Contains(errBuf.String(), ErrPrebuiltBundleRequired.Error()) {
		t.Fatalf("expected ErrPrebuiltBundleRequired on unpacked SourceDir, got code=%d err=%s", codeUnpacked, errBuf.String())
	}

	// (d) Offline SourceDir without SHA256SUMS or explicit flags fails closed with ErrChecksumRequired,
	// and succeeds when explicit --sha256 + --binary-sha256 flags are passed.
	src160, _, _, _, zipSHA160, exeSHA160, _ := buildPrebuiltReleaseFixture(t, "1.6.0")
	_ = os.Remove(filepath.Join(src160, "SHA256SUMS"))
	errBuf.Reset()
	_, codeNoSums := RunUpdate(UpdateOptions{
		TargetDir: t.TempDir(),
		SourceDir: src160,
		Register:  "none",
	}, &out, &errBuf)
	if codeNoSums == 0 || !strings.Contains(errBuf.String(), ErrChecksumRequired.Error()) {
		t.Fatalf("expected ErrChecksumRequired without SHA256SUMS, got code=%d err=%s", codeNoSums, errBuf.String())
	}

	ws := t.TempDir()
	errBuf.Reset()
	repOffline, codeOffline := RunUpdate(UpdateOptions{
		Workspace:    ws,
		SourceDir:    src160,
		SHA256:       zipSHA160,
		BinarySHA256: exeSHA160,
		Register:     "none",
	}, &out, &errBuf)
	if codeOffline != 0 || repOffline == nil || repOffline.TargetDir != filepath.Join(ws, ".gsd") {
		t.Fatalf("expected offline update with explicit SHA flags to succeed into <ws>/.gsd, got code=%d err=%s", codeOffline, errBuf.String())
	}

	// (e) Single-resolution immutable tag from latest -> v1.7.0, plus tampered SHA256SUMS / missing SHA256SUMS rejection
	_, _, zipBytes170, exeBytes170, zipSHA170, exeSHA170, sums170 := buildPrebuiltReleaseFixture(t, "1.7.0")
	verZip170 := bundle.VersionedBundleFilename("1.7.0")
	binName := platformReleaseAssetName()
	var latestHits int32
	serveSums := sums170

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			atomic.AddInt32(&latestHits, 1)
			_, _ = w.Write([]byte(`{"tag_name":"v1.7.0"}`))
		case "/releases/download/v1.7.0/SHA256SUMS":
			if serveSums == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(serveSums))
		case "/releases/download/v1.7.0/" + verZip170:
			_, _ = w.Write(zipBytes170)
		case "/releases/download/v1.7.0/" + binName:
			_, _ = w.Write(exeBytes170)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Missing SHA256SUMS fails closed
	serveSums = ""
	errBuf.Reset()
	_, codeMissingSums := RunUpdate(UpdateOptions{
		Workspace:  ws,
		ReleaseURL: srv.URL + "/releases/latest/download",
		Register:   "none",
	}, &out, &errBuf)
	if codeMissingSums == 0 || !strings.Contains(errBuf.String(), ErrChecksumManifestMissing.Error()) {
		t.Fatalf("expected ErrChecksumManifestMissing when SHA256SUMS 404s, got code=%d err=%s", codeMissingSums, errBuf.String())
	}

	// Tampered SHA256SUMS fails closed with ErrChecksumMismatch and leaves v1.6.0 active in ws/.gsd
	serveSums = fmt.Sprintf("%s  %s\n%s  %s\n", strings.Repeat("0", 64), verZip170, exeSHA170, binName)
	errBuf.Reset()
	_, codeTampered := RunUpdate(UpdateOptions{
		Workspace:  ws,
		ReleaseURL: srv.URL + "/releases/latest/download",
		Register:   "none",
	}, &out, &errBuf)
	if codeTampered == 0 || !strings.Contains(errBuf.String(), ErrChecksumMismatch.Error()) {
		t.Fatalf("expected ErrChecksumMismatch on tampered digest, got code=%d err=%s", codeTampered, errBuf.String())
	}
	rmStill160, err := ReadRuntimeManifest(filepath.Join(ws, ".gsd"))
	if err != nil || rmStill160.ActiveVersion != "1.6.0" {
		t.Fatalf("expected active version to remain 1.6.0 after failed update, got %+v (err=%v)", rmStill160, err)
	}

	// Valid SHA256SUMS upgrades ws/.gsd to 1.7.0 with exactly 1 latest resolution call for this invocation
	atomic.StoreInt32(&latestHits, 0)
	serveSums = fmt.Sprintf("%s  %s\n%s  %s\n", zipSHA170, verZip170, exeSHA170, binName)
	errBuf.Reset()
	rep170, code170 := RunUpdate(UpdateOptions{
		Workspace:  ws,
		ReleaseURL: srv.URL + "/releases/latest/download",
		Register:   "none",
	}, &out, &errBuf)
	if code170 != 0 || rep170 == nil {
		t.Fatalf("expected valid update to 1.7.0 to succeed, got code=%d err=%s", code170, errBuf.String())
	}
	if gotHits := atomic.LoadInt32(&latestHits); gotHits != 1 {
		t.Fatalf("expected latest resolved exactly once, got %d hits", gotHits)
	}
	rm170, err := ReadRuntimeManifest(filepath.Join(ws, ".gsd"))
	if err != nil || rm170.ActiveVersion != "1.7.0" || rm170.PreviousVersion != "1.6.0" || len(rm170.InstalledBundles) != 2 {
		t.Fatalf("unexpected RuntimeManifest after upgrade to 1.7.0: %+v (err=%v)", rm170, err)
	}

	// (f) Downgrade from 1.7.0 -> 1.6.0 without --force fails with ErrDowngradeRefused
	errBuf.Reset()
	_, codeDown := RunUpdate(UpdateOptions{
		Workspace:    ws,
		SourceDir:    src160,
		SHA256:       zipSHA160,
		BinarySHA256: exeSHA160,
		Register:     "none",
	}, &out, &errBuf)
	if codeDown == 0 || !strings.Contains(errBuf.String(), ErrDowngradeRefused.Error()) {
		t.Fatalf("expected ErrDowngradeRefused without --force, got code=%d err=%s", codeDown, errBuf.String())
	}
}


