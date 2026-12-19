package backlogexec

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestVerifyCloseBaselineAcceptsPublishedWindowsBuild(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("exercises Windows amd64 release admission")
	}
	if err := VerifyCloseBaseline("1.13.0", "2e0de25"); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCloseBaseline(t *testing.T) {
	want := CloseCommit
	supported := CloseBaselineSupported()
	for _, tt := range []struct {
		version, commit string
		ok              bool
	}{
		{CloseVersion, want, supported},
		{"v" + CloseVersion, want, supported},
		{"1.13.1", want, false},
		{CloseVersion + "-rc1", want, false},
		{CloseVersion, "deadbee", false},
		{CloseVersion, "", false},
	} {
		if err := VerifyCloseBaseline(tt.version, tt.commit); (err == nil) != tt.ok {
			t.Errorf("version %q (%q), want admitted=%t, got %v", tt.version, tt.commit, tt.ok, err)
		}
	}
}

func TestCertifiedCloseCommitDistinguishesPlatformBuilds(t *testing.T) {
	for _, tt := range []struct {
		goos, arch, commit string
		ok                 bool
	}{
		{"windows", "amd64", "2e0de25", true},
		{"windows", "amd64", "5d47e8d", true},
		{"linux", "amd64", "2e0de25", true},
		{"linux", "amd64", "5d47e8d", false},
		{"linux", "arm64", "2e0de25", false},
		{"darwin", "amd64", "2e0de25", false},
	} {
		if got := certifiedCloseBuild(tt.goos, tt.arch, tt.commit); got != tt.ok {
			t.Errorf("%s/%s commit %q admitted=%t, want %t", tt.goos, tt.arch, tt.commit, got, tt.ok)
		}
	}
}

func TestVerifyCloseBuildRequiresATrustedDigestForTheReportedCommit(t *testing.T) {
	if !CloseBaselineSupported() {
		t.Skip("no certified close build for this platform")
	}
	var published string
	for _, b := range certifiedCloseBuilds {
		if b.goos == runtime.GOOS && b.goarch == runtime.GOARCH && b.commit == CloseCommit {
			published = b.sha256
		}
	}
	if err := VerifyCloseBuild(CloseVersion, CloseCommit, published); err != nil {
		t.Fatalf("published build refused: %v", err)
	}
	if err := VerifyCloseBuild("v"+CloseVersion, CloseCommit, strings.ToUpper(published)); err != nil {
		t.Fatalf("digest comparison must be case-insensitive: %v", err)
	}
	// A binary that reports a certified version and commit but is not the certified build is refused.
	for _, digest := range []string{"", strings.Repeat("0", 64), "sha-of-a-forged-build"} {
		if err := VerifyCloseBuild(CloseVersion, CloseCommit, digest); err == nil {
			t.Errorf("digest %q reporting a certified commit was admitted", digest)
		}
	}
	if err := VerifyCloseBuild("1.14.0", CloseCommit, published); err == nil {
		t.Error("a wrong version was admitted by digest")
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		const custom = "46974ea86852ea50c5e106b41dc7c773b27fbac4ba9b96d7a4f233084c386b27"
		if err := VerifyCloseBuild(CloseVersion, CustomWindowsAMD64Commit, custom); err != nil {
			t.Fatalf("supported custom Windows build refused: %v", err)
		}
		if err := VerifyCloseBuild(CloseVersion, CloseCommit, custom); err == nil {
			t.Error("the custom digest was admitted under the published commit")
		}
		if err := VerifyCloseBuild(CloseVersion, CustomWindowsAMD64Commit, published); err == nil {
			t.Error("the published digest was admitted under the custom commit")
		}
	}
}

func TestRegisteredFixtureDigestIsTrustedOnlyUntilRestored(t *testing.T) {
	if !CloseBaselineSupported() {
		t.Skip("no certified close build for this platform")
	}
	digest := strings.Repeat("ab", 32)
	restore := RegisterCertifiedBuildForTest(CloseCommit, digest)
	if err := VerifyCloseBuild(CloseVersion, CloseCommit, digest); err != nil || !IsTrustedCloseDigest(digest) {
		t.Fatalf("registered fixture not trusted: %v", err)
	}
	restore()
	if IsTrustedCloseDigest(digest) || VerifyCloseBuild(CloseVersion, CloseCommit, digest) == nil {
		t.Fatal("fixture digest stayed trusted after restore")
	}
}

// The trusted digests must stay equal to the pins that provisioning installs, which backlogexec cannot import.
func TestCertifiedPublishedDigestsMatchProvisioningPins(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "deploy", "backlogit.go"))
	if err != nil {
		t.Fatal(err)
	}
	pins := regexp.MustCompile(`"backlogit-(darwin|linux|windows)-(amd64|arm64)(?:\.exe)?":\s+"([0-9a-f]{64})"`).FindAllStringSubmatch(string(source), -1)
	if len(pins) < 6 {
		t.Fatalf("found %d provisioning pins, want all six platforms", len(pins))
	}
	// The first six matches are compiledBacklogitDistribution's current release; later ones are legacy migration pins.
	for _, pin := range pins[:6] {
		found := false
		for _, b := range certifiedCloseBuilds {
			found = found || (b.goos == pin[1] && b.goarch == pin[2] && b.commit == CloseCommit && b.sha256 == pin[3])
		}
		if !found {
			t.Errorf("provisioning pin %s/%s %s is missing from the certified close digests", pin[1], pin[2], pin[3])
		}
	}
	published := 0
	for _, b := range certifiedCloseBuilds {
		if b.commit == CloseCommit {
			published++
		}
	}
	if published != 6 {
		t.Errorf("%d published digests, want 6", published)
	}
}

func TestPublishedAndSupportedCustomDigestsAreTrusted(t *testing.T) {
	for _, digest := range []string{
		PublishedWindowsAMD64SHA256,
		"b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9",
		"46974ea86852ea50c5e106b41dc7c773b27fbac4ba9b96d7a4f233084c386b27",
	} {
		if !IsTrustedCloseDigest(digest) {
			t.Errorf("certified digest %s is not trusted", digest)
		}
	}
	if IsTrustedCloseDigest("") || IsTrustedCloseDigest(strings.Repeat("0", 64)) {
		t.Error("an unknown digest is trusted")
	}
}

func TestIsEngineBootstrapCopyIsDigestBased(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	elf := write("elf", append([]byte("\x7fELF"), []byte("unknown build")...))
	if ok, err := IsEngineBootstrapCopy(elf, ""); err != nil || ok {
		t.Fatalf("an ELF with unknown bytes was recognized: %v, %v", ok, err)
	}
	sum := sha256.Sum256([]byte("pinned build"))
	pinned := hex.EncodeToString(sum[:])
	copyOfPinned := write("pinned", []byte("pinned build"))
	if ok, _ := IsEngineBootstrapCopy(copyOfPinned, pinned); !ok {
		t.Error("a copy of the workspace-pinned executable was not recognized")
	}
	if ok, _ := IsEngineBootstrapCopy(copyOfPinned, ""); ok {
		t.Error("an unpinned, uncertified executable was recognized")
	}
	restore := RegisterCertifiedBuildForTest(CloseCommit, pinned)
	defer restore()
	if ok, _ := IsEngineBootstrapCopy(copyOfPinned, ""); !ok {
		t.Error("a copy with a trusted certified digest was not recognized")
	}
	if _, err := IsEngineBootstrapCopy(filepath.Join(dir, "missing"), ""); err == nil {
		t.Error("a missing file was not reported")
	}
}
