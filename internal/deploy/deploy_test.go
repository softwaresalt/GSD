package deploy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/version"
)

func TestRunInstallFromZipBundle(t *testing.T) {
	_, zipPath, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, version.Version)

	targetWs := t.TempDir()
	var registeredTarget, registeredHome string
	var out, errBuf bytes.Buffer

	rep, code := RunInstall(InstallOptions{
		Workspace:        targetWs,
		Preset:           "full",
		Register:         "copilot-cli",
		HomePath:         zipPath,
		SkipPackBinaries: true,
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
	_ = os.WriteFile(envLocal, []byte("# comment\nU7_TEST_ENV_ONE=\"quoted_val\"\nU7_TEST_ENV_TWO='single_quoted'\n"), 0o644)
	_ = os.Unsetenv("U7_TEST_ENV_ONE")
	_ = os.Unsetenv("U7_TEST_ENV_TWO")
	t.Cleanup(func() {
		_ = os.Unsetenv("U7_TEST_ENV_ONE")
		_ = os.Unsetenv("U7_TEST_ENV_TWO")
	})

	if err := LoadEnvLocal(ws); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("U7_TEST_ENV_ONE") != "quoted_val" || os.Getenv("U7_TEST_ENV_TWO") != "single_quoted" {
		t.Fatalf("unexpected env values: %q / %q", os.Getenv("U7_TEST_ENV_ONE"), os.Getenv("U7_TEST_ENV_TWO"))
	}

	repoRoot := version.Home()
	_, trustedZipPath, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, version.Version)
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
		Workspace:        ws,
		Preset:           "standard",
		Packs:            "all",
		Register:         "none",
		HomePath:         trustedZipPath,
		SkipPackBinaries: true,
		Interactive:      true,
		Force:            true,
		Stdin:            strings.NewReader("y\nn\ny\nn\n"),
	}, &out, &errBuf)
	if code != ExitOK || rep == nil || len(rep.SelectedPacks) != len(RegistryPacks(repoRoot)) {
		t.Fatalf("expected --packs all to select every registry pack, got code=%d rep=%+v", code, rep)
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
		Workspace:        ws,
		Preset:           "standard",
		Packs:            "backlogit,graphtor-docs",
		Register:         "none",
		HomePath:         trustedZipPath,
		SkipPackBinaries: true,
		Force:            true,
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
		Workspace:        ws,
		Preset:           "standard",
		Packs:            "backlogit,strict-safety,continuous-learning",
		Register:         "none",
		HomePath:         trustedZipPath,
		SkipPackBinaries: true,
		Force:            true,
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
		repP, codeP := RunInstall(InstallOptions{Workspace: t.TempDir(), Preset: preset, Register: "none", HomePath: trustedZipPath}, &out, &errBuf)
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
		Workspace:        ws,
		Preset:           "standard",
		Packs:            "backlogit,agent-intercom",
		Register:         "none",
		HomePath:         trustedZipPath,
		SkipPackBinaries: true,
		Force:            true,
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
		HomePath:  trustedZipPath,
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

	// 2. RunInstall provisions <targetWs>/.bin/gsd(.exe), gsd-assets-v<ver>.zip, gsd-assets.zip, runtime-manifest.json, and .gitignore rules.
	ver := bundle.NormalizeSemver(version.Version)
	verZipName := bundle.VersionedBundleFilename(ver)
	_, zipPath, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, ver)

	targetWs := t.TempDir()
	runGit := exec.Command("git", "init", "-q", targetWs)
	if output, err := runGit.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, output)
	}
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

	gsdDir := filepath.Join(targetWs, ".bin")
	for _, wantFile := range []string{
		platformExecutableName(),
		verZipName,
		bundle.DefaultBundleFilename,
		bundle.RuntimeManifestFilename,
	} {
		if _, err := os.Stat(filepath.Join(gsdDir, wantFile)); err != nil {
			t.Fatalf("expected %s provisioned in %s: %v", wantFile, gsdDir, err)
		}
		if _, err := os.Stat(filepath.Join(targetWs, ".gsd", "config.yaml")); err != nil {
			t.Fatalf("expected config.yaml provisioned in <ws>/.gsd: %v", err)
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
	for _, rule := range []string{"# gsd-runtime-ignore", ".bin/", "/.env", "/.env.*", "!/.env.example", ".gsd/backups/", ".gsd/gates/"} {
		if !strings.Contains(giText, rule) {
			t.Fatalf(".gitignore missing %q:\n%s", rule, giText)
		}
	}
	if strings.Contains(giText, ".gsd/*") {
		t.Fatalf(".gitignore contains overbroad runtime rule not backed by the plan:\n%s", giText)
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
	if codeOffline != 0 || repOffline == nil || repOffline.TargetDir != filepath.Join(ws, ".bin") {
		t.Fatalf("expected offline update with explicit SHA flags to succeed into <ws>/.bin, got code=%d err=%s", codeOffline, errBuf.String())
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
	rmStill160, err := ReadRuntimeManifest(filepath.Join(ws, ".bin"))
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
	rm170, err := ReadRuntimeManifest(filepath.Join(ws, ".bin"))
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

func TestResolveReleaseTagAndDownloadFileURLSemverAndRedirectHardening(t *testing.T) {
	const marker = "238.005-T:TestResolveReleaseTagAndDownloadFileURLSemverAndRedirectHardening"

	t.Run("ResolveReleaseTag rejects unsafe endpoint URLs", func(t *testing.T) {
		ctx := context.Background()
		for _, badURL := range []string{
			"http://example.com/releases/download/v1.7.0",
			"file:///tmp/releases/download/v1.7.0",
			"ftp://example.com/releases/download/v1.7.0",
			"https://user:pass@example.com/releases/download/v1.7.0",
			"https://example.com/releases/download/v1.7.0?foo=bar",
			"https://example.com/releases/download/v1.7.0#frag",
			"https://example.com/releases/download/v1.7.0?",
			"http://0.0.0.0/releases/download/v1.7.0",
			"http://169.254.169.254/releases/download/v1.7.0",
			"http://[fe80::1]/releases/download/v1.7.0",
		} {
			if _, _, err := ResolveReleaseTag(ctx, badURL); err == nil {
				t.Fatalf("%s: ResolveReleaseTag(%q) succeeded, expected error", marker, badURL)
			}
			if err := downloadFile(context.Background(), badURL, filepath.Join(t.TempDir(), "out.bin"), 0o644); err == nil {
				t.Fatalf("%s: downloadFile(%q) succeeded, expected error", marker, badURL)
			}
		}

		// RunUpdate must also validate baseURL when opts.Version != ""
		var out, errBuf bytes.Buffer
		if _, code := RunUpdate(UpdateOptions{
			Workspace:  t.TempDir(),
			Version:    "1.7.0",
			ReleaseURL: "http://example.com/releases/latest/download",
			Register:   "none",
		}, &out, &errBuf); code == 0 {
			t.Fatalf("%s: RunUpdate with opts.Version and non-loopback http ReleaseURL must fail", marker)
		}
	})

	t.Run("ResolveReleaseTag accepts loopback and normalizes semver and rejects unsafe Location", func(t *testing.T) {
		ctx := context.Background()
		for _, good := range []string{
			"http://127.0.0.1:8080/releases/download/V1.7.0",
			"http://localhost:8080/releases/download/v1.7.0",
			"http://[::1]:8080/releases/download/1.7.0",
		} {
			tag, assetBase, err := ResolveReleaseTag(ctx, good)
			if err != nil || tag != "v1.7.0" || !strings.HasSuffix(assetBase, "/releases/download/v1.7.0") {
				t.Fatalf("%s: ResolveReleaseTag(%q) = (%q, %q, %v)", marker, good, tag, assetBase, err)
			}
		}

		// Reject invalid semver and unsafe Location headers (query/fragment/downgrade).
		locToServe := "/releases/tag/v1.8.0?token=bad"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", locToServe)
			w.WriteHeader(http.StatusFound)
		}))
		defer srv.Close()

		for _, badLoc := range []string{
			"/releases/tag/v1.8.0?token=bad",
			"/releases/tag/v1.8.0#frag",
			"http://example.com/releases/tag/v1.8.0",
			"/releases/tag/not-a-semver",
		} {
			locToServe = badLoc
			if _, _, err := ResolveReleaseTag(ctx, srv.URL); err == nil {
				t.Fatalf("%s: expected ResolveReleaseTag to reject Location %q", marker, badLoc)
			}
		}
	})

	t.Run("validateDownloadRedirectURL permits signed HTTPS query redirects and blocks downgrades/userinfo/fragments/hops", func(t *testing.T) {
		httpsOrigin, _ := url.Parse("https://github.com/softwaresalt/GSD/releases/download/v1.7.0/SHA256SUMS")
		signedCDN, _ := url.Parse("https://objects.githubusercontent.com/github-production-release-asset/123?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Signature=deadbeef&token=abc")
		if err := validateDownloadRedirectURL(signedCDN, []*http.Request{{URL: httpsOrigin}}); err != nil {
			t.Fatalf("%s: signed HTTPS CDN redirect with query params must be permitted, got %v", marker, err)
		}

		// Reject HTTPS -> HTTP downgrade (even to loopback).
		loopHTTP, _ := url.Parse("http://127.0.0.1:8080/asset?token=abc")
		if err := validateDownloadRedirectURL(loopHTTP, []*http.Request{{URL: httpsOrigin}}); err == nil {
			t.Fatalf("%s: expected HTTPS-to-HTTP downgrade redirect to fail", marker)
		}

		// Reject non-loopback HTTPS -> loopback HTTPS redirect.
		loopHTTPS, _ := url.Parse("https://127.0.0.1:8080/asset?token=abc")
		if err := validateDownloadRedirectURL(loopHTTPS, []*http.Request{{URL: httpsOrigin}}); err == nil {
			t.Fatalf("%s: expected non-loopback to loopback redirect to fail", marker)
		}

		// Reject userinfo, fragment, link-local, and >= maxDownloadRedirects.
		for _, badTarget := range []string{
			"https://user:pass@objects.githubusercontent.com/asset?sig=1",
			"https://objects.githubusercontent.com/asset#frag",
			"https://169.254.169.254/latest/meta-data",
			"ftp://objects.githubusercontent.com/asset",
		} {
			u, _ := url.Parse(badTarget)
			if err := validateDownloadRedirectURL(u, []*http.Request{{URL: httpsOrigin}}); err == nil {
				t.Fatalf("%s: expected redirect to %q to fail", marker, badTarget)
			}
		}
		many := make([]*http.Request, maxDownloadRedirects)
		for i := range many {
			many[i] = &http.Request{URL: httpsOrigin}
		}
		if err := validateDownloadRedirectURL(signedCDN, many); err == nil {
			t.Fatalf("%s: expected >= maxDownloadRedirects hops to fail", marker)
		}
	})

	t.Run("downloadFile enforces signed redirect success and maxDownloadFileBytes cap", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/asset":
				http.Redirect(w, r, srv.URL+"/cdn?X-Amz-Signature=ok&token=1", http.StatusFound)
			case "/cdn":
				_, _ = w.Write([]byte("signed-payload"))
			case "/big":
				_, _ = w.Write(bytes.Repeat([]byte("A"), 64))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		dst := filepath.Join(t.TempDir(), "asset.txt")
		if err := downloadFile(context.Background(), srv.URL+"/asset", dst, 0o644); err != nil {
			t.Fatalf("%s: downloadFile signed-query loopback redirect failed: %v", marker, err)
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != "signed-payload" {
			t.Fatalf("%s: downloaded content = %q, err=%v", marker, got, err)
		}

		prevMax := maxDownloadFileBytes
		maxDownloadFileBytes = 32
		t.Cleanup(func() { maxDownloadFileBytes = prevMax })
		if err := downloadFile(context.Background(), srv.URL+"/big", filepath.Join(t.TempDir(), "big.bin"), 0o644); err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed size") {
			t.Fatalf("%s: expected size cap error, got %v", marker, err)
		}
	})
}

func TestInstallAcquisitionPolicy(t *testing.T) {
	const marker = "244.007-T:TestInstallAcquisitionPolicy"
	policy, err := installAcquisitionPolicy(InstallOptions{Offline: true, SkipPackBinaries: true})
	if err != nil {
		t.Fatalf("%s: policy err=%v", marker, err)
	}
	if policy.AllowNetwork || policy.ProvisionPacks {
		t.Fatalf("%s: offline skipped policy=%+v", marker, policy)
	}
	policy, err = installAcquisitionPolicy(InstallOptions{})
	if err != nil || !policy.AllowNetwork || !policy.ProvisionPacks {
		t.Fatalf("%s: default policy=%+v err=%v", marker, policy, err)
	}
}

func TestLoadEnvLocalSafeValues(t *testing.T) {
	const marker = "244.007-T:TestLoadEnvLocalSafeValues"
	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, ".env.local"), []byte("U7_SAFE_VALUE=loaded\n"), 0o600)
	_ = os.Unsetenv("U7_SAFE_VALUE")
	t.Cleanup(func() { _ = os.Unsetenv("U7_SAFE_VALUE") })
	if err := LoadEnvLocal(ws); err != nil {
		t.Fatalf("%s: LoadEnvLocal err=%v", marker, err)
	}
	if os.Getenv("U7_SAFE_VALUE") != "loaded" {
		t.Fatalf("%s: safe env was not loaded", marker)
	}
}

func TestRunInstallSingleBinaryBootstrapAndOfflineRefusal(t *testing.T) {
	ver := bundle.NormalizeSemver(version.Version)
	_, _, zipBytes, exeBytes, _, _, sumsText := buildPrebuiltReleaseFixture(t, ver)
	verZipName := bundle.VersionedBundleFilename(ver)
	binAssetName := platformReleaseAssetName()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/releases/download/v" + ver + "/SHA256SUMS":
			_, _ = w.Write([]byte(sumsText))
		case "/releases/download/v" + ver + "/" + verZipName:
			_, _ = w.Write(zipBytes)
		case "/releases/download/v" + ver + "/" + binAssetName:
			_, _ = w.Write(exeBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ws := t.TempDir()
	var out, errBuf bytes.Buffer
	rep, code := RunInstall(InstallOptions{
		Workspace:        ws,
		Preset:           "starter",
		Register:         "none",
		ReleaseURL:       srv.URL + "/releases/latest/download",
		SkipPackBinaries: true,
	}, &out, &errBuf)
	if code != ExitOK || rep == nil || rep.Status != "ok" {
		t.Fatalf("single-binary bootstrap failed: code=%d rep=%+v err=%s", code, rep, errBuf.String())
	}
	for _, rel := range []string{
		filepath.Join(".bin", platformExecutableName()),
		filepath.Join(".bin", verZipName),
		filepath.Join(".bin", bundle.DefaultBundleFilename),
		filepath.Join(".bin", bundle.RuntimeManifestFilename),
	} {
		if _, err := os.Lstat(filepath.Join(ws, rel)); err != nil {
			t.Fatalf("missing bootstrapped %s: %v", rel, err)
		}
	}
	if requests.Load() < 3 {
		t.Fatalf("expected sums, bundle, and executable requests, got %d", requests.Load())
	}

	t.Run("online JSON stdout", func(t *testing.T) {
		requests.Store(0)
		var stdout, stderr bytes.Buffer
		rep, code := RunInstall(InstallOptions{
			Workspace:        t.TempDir(),
			Preset:           "starter",
			Register:         "none",
			ReleaseURL:       srv.URL + "/releases/latest/download",
			SkipPackBinaries: true,
			EmitJSON:         true,
		}, &stdout, &stderr)
		if code != ExitOK || rep == nil || requests.Load() < 3 {
			t.Fatalf("online bootstrap code=%d requests=%d stderr=%s", code, requests.Load(), stderr.String())
		}
		// The CLI appends the install report to the same writer it passed to RunInstall.
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintln(&stdout, string(raw)); err != nil {
			t.Fatal(err)
		}
		var decoded InstallReport
		if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
			t.Fatalf("install stdout is not a single JSON document: %v; stdout=%q", err, stdout.String())
		}
		if decoded.Status != "ok" || decoded.ExitCode != ExitOK {
			t.Fatalf("unexpected install report: status=%q code=%d", decoded.Status, decoded.ExitCode)
		}
	})

	for _, bootstrap := range []bool{false, true} {
		requests.Store(0)
		offlineWS := t.TempDir()
		out.Reset()
		errBuf.Reset()
		failed, offlineCode := RunInstall(InstallOptions{
			Workspace:  offlineWS,
			Preset:     "starter",
			Register:   "none",
			Bootstrap:  bootstrap,
			Offline:    true,
			ReleaseURL: srv.URL + "/releases/latest/download",
		}, &out, &errBuf)
		if offlineCode != ExitBootstrap || failed == nil || failed.Status != "failed" || requests.Load() != 0 {
			t.Fatalf("offline bootstrap=%v code=%d rep=%+v requests=%d err=%s", bootstrap, offlineCode, failed, requests.Load(), errBuf.String())
		}
	}
}

func TestResolveInstallHomeRejectsBareAndWrongVersionOverrides(t *testing.T) {
	ws := t.TempDir()
	bare := t.TempDir()
	if got, err := ResolveInstallHomeE(bare, ws); err == nil || got != "" {
		t.Fatalf("bare explicit home=%q err=%v, want fail-closed error", got, err)
	}
	t.Setenv("GSD_HOME", bare)
	if got, err := ResolveInstallHomeE("", ws); err == nil || got != "" {
		t.Fatalf("bare GSD_HOME=%q err=%v, want fail-closed error", got, err)
	}
	t.Setenv("GSD_HOME", "")

	_, wrongZip, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, "0.0.1")
	if got, err := ResolveInstallHomeE(wrongZip, ws); err == nil || got != "" || !errors.Is(err, bundle.ErrBundleVersionMismatch) {
		t.Fatalf("wrong-version home=%q err=%v, want ErrBundleVersionMismatch", got, err)
	}
}

func TestImplicitRuntimePairRequiresVerifiedProvenance(t *testing.T) {
	t.Setenv("GSD_HOME", "")
	_, zipPath, zipRaw, exeRaw, zipSHA, exeSHA, sums := buildPrebuiltReleaseFixture(t, version.Version)
	zipName := filepath.Base(zipPath)
	exeName := platformReleaseAssetName()
	manifest, err := json.Marshal(bundle.RuntimeManifest{
		SchemaVersion:    bundle.RuntimeManifestSchemaVersion,
		ActiveVersion:    version.Version,
		ReleaseTag:       "v" + version.Version,
		ExecutablePath:   exeName,
		ExecutableSHA256: exeSHA,
		BundlePath:       zipName,
		BundleSHA256:     zipSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		localFile   string
		local       []byte
		releaseSums string
		wantErr     error
	}{
		{"offline-unverified", "", nil, "", ErrChecksumRequired},
		{"offline-local-sums", "SHA256SUMS", []byte(sums), "", ErrChecksumRequired},
		{"offline-local-manifest", bundle.RuntimeManifestFilename, manifest, "", ErrChecksumRequired},
		{"publisher-bundle-mismatch", "SHA256SUMS", []byte(sums), strings.ReplaceAll(sums, zipSHA, strings.Repeat("0", 64)), ErrChecksumMismatch},
		{"publisher-executable-mismatch", "SHA256SUMS", []byte(sums), strings.ReplaceAll(sums, exeSHA, strings.Repeat("0", 64)), ErrChecksumMismatch},
		{"publisher-verified-pair", "", nil, sums, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			source := filepath.Join(workspace, ".gsd")
			if err := os.Mkdir(source, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, raw := range map[string][]byte{zipName: zipRaw, exeName: exeRaw, tc.localFile: tc.local} {
				if name != "" {
					if err := os.WriteFile(filepath.Join(source, name), raw, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/releases/download/v"+version.Version+"/SHA256SUMS" {
					http.NotFound(w, r)
					return
				}
				_, _ = io.WriteString(w, tc.releaseSums)
			}))
			defer srv.Close()
			opts := InstallOptions{
				Workspace: workspace, Preset: "starter", Register: "none", SkipPackBinaries: true,
				Offline: tc.releaseSums == "", ReleaseURL: srv.URL + "/releases/latest/download",
			}
			var stderr bytes.Buffer
			report, code := RunInstall(opts, io.Discard, &stderr)
			activeExe := filepath.Join(workspace, ".bin", platformExecutableName())
			if tc.wantErr != nil {
				if code != ExitBootstrap || report == nil || !strings.Contains(report.Error, tc.wantErr.Error()) {
					t.Errorf("installed unverified source: code=%d report=%+v stderr=%s", code, report, &stderr)
				}
				if _, err := os.Lstat(activeExe); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("unverified executable reached active path: %v", err)
				}
			} else {
				if code != ExitOK || report == nil {
					t.Fatalf("verified install: code=%d report=%+v stderr=%s", code, report, &stderr)
				}
				if got, err := os.ReadFile(activeExe); err != nil || !bytes.Equal(got, exeRaw) {
					t.Fatalf("activated executable differs from verified fixture: %v", err)
				}
			}
			wantRequests := int32(1)
			if opts.Offline {
				wantRequests = 0
			}
			if got := requests.Load(); got != wantRequests {
				t.Errorf("publisher requests = %d, want %d", got, wantRequests)
			}
		})
	}
}

func TestResolveInstallHomeDoesNotTrustImplicitSourceWorkspace(t *testing.T) {
	ws := t.TempDir()
	for _, rel := range []string{
		"templates/harness-config.yaml.tmpl",
		"schemas/harness-config.schema.json",
		"internal/deploy/deploy.go",
	} {
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	aliasDir := filepath.Join(ws, ".bin")
	if err := os.MkdirAll(aliasDir, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(aliasDir, bundle.DefaultBundleFilename)
	if err := os.WriteFile(alias, []byte("PK\x05\x06"+strings.Repeat("\x00", 18)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveInstallHomeE("", ws); got != "" || got == ws {
		t.Fatalf("implicit source workspace resolved home=%q err=%v", got, err)
	}
}

func TestLoadEnvLocalRejectsCaseFoldedProcessOverrides(t *testing.T) {
	for _, key := range []string{"gSd_Home", "PaTh", "HtTpS_PrOxY", "sSl_CeRt_FiLe", "GiT_Config_Nosystem", "lD_Preload", "Gh_ToKeN"} {
		t.Run(key, func(t *testing.T) {
			ws := t.TempDir()
			if err := os.WriteFile(filepath.Join(ws, ".env.local"), []byte(key+"=forbidden\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := LoadEnvLocal(ws); err == nil {
				t.Fatalf("expected %s to be refused", key)
			}
		})
	}
}

func TestEnsureWorkspaceRuntimeIgnoreRulesRefusesToOverrideOperatorNegation(t *testing.T) {
	ws := t.TempDir()
	runGit := exec.Command("git", "init", ws)
	if out, err := runGit.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	var raw strings.Builder
	for _, rule := range runtimeIgnoreRules {
		raw.WriteString(rule)
		raw.WriteByte('\n')
	}
	raw.WriteString("!/.env.local\n")
	original := raw.String()
	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte(raw.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureWorkspaceRuntimeIgnoreRules(ws, ""); err == nil || !strings.Contains(err.Error(), "operator negations") {
		t.Fatalf("operator negation error=%v", err)
	}
	if got := mustReadFile(t, filepath.Join(ws, ".gitignore")); got != original {
		t.Fatalf("operator negation file changed despite refusal:\ngot:\n%s\nwant:\n%s", got, original)
	}
}

func TestEnsureWorkspaceRuntimeIgnoreRulesIgnoreShipmentBranchBindings(t *testing.T) {
	ws := t.TempDir()
	if out, err := exec.Command("git", "init", ws).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if _, err := EnsureWorkspaceRuntimeIgnoreRules(ws, ""); err != nil {
		t.Fatalf("ensure ignore rules: %v", err)
	}
	check := exec.Command("git", "check-ignore", "-q", "--", ".gsd/gates/shipment-branch/9-S.branch")
	check.Dir = ws
	if err := check.Run(); err != nil {
		t.Fatalf("the installed rules must ignore the GSD-owned shipment branch binding: %v", err)
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRunInstallForcePreservesCompatibilityConfig(t *testing.T) {
	_, zipPath, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, version.Version)
	ws := t.TempDir()
	gsdDir := filepath.Join(ws, ".gsd")
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	original := `# operator-owned compatibility
schema_version: "1.5.0"
preset: starter
capability_packs: []
backlog:
  verified_cascade_minor_lines: []
  min_cascade_version: "1.14.0"
  verified_minor_lines: ["1.14"]
  engine_compatibility:
    min_version: "1.14.0"
model_routing:
  stage:
    model_family: operator-family
`
	configPath := filepath.Join(gsdDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	rep, code := RunInstall(InstallOptions{
		Workspace: ws, Preset: "full", Register: "none", HomePath: zipPath,
		Force: true, SkipPackBinaries: true,
	}, &out, &errBuf)
	if code != ExitOK || rep == nil {
		t.Fatalf("force install code=%d rep=%+v err=%s", code, rep, errBuf.String())
	}
	raw := mustReadFile(t, configPath)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(configPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("forced config rewrite mode=%o, want 0600", info.Mode().Perm())
		}
	}
	for _, want := range []string{
		"# operator-owned compatibility",
		`schema_version: "1.5.0"`,
		"verified_cascade_minor_lines: []",
		`min_cascade_version: "1.14.0"`,
		`verified_minor_lines: ["1.14"]`,
		"engine_compatibility:",
		`min_version: "1.14.0"`,
		"model_routing:",
		"model_family: operator-family",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("force install lost compatibility setting %q:\n%s", want, raw)
		}
	}
}

func TestRunInstallForcePropagatesConfigBackupFailure(t *testing.T) {
	_, zipPath, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, version.Version)
	ws := t.TempDir()
	gsdDir := filepath.Join(ws, ".gsd")
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(gsdDir, "config.yaml")
	const original = "schema_version: \"1.5.0\"\npreset: starter\ncapability_packs: []\n"
	if err := os.WriteFile(configPath, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gsdDir, "backups"), []byte("blocks backup directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	rep, code := RunInstall(InstallOptions{
		Workspace: ws, Preset: "full", Register: "none", HomePath: zipPath,
		Force: true, SkipPackBinaries: true,
	}, &out, &errBuf)
	if code != ExitScaffold || rep == nil || rep.Status != "failed" {
		t.Fatalf("backup failure code=%d rep=%+v err=%s", code, rep, errBuf.String())
	}
	if got := mustReadFile(t, configPath); got != original {
		t.Fatalf("config changed despite backup failure:\n%s", got)
	}
}
