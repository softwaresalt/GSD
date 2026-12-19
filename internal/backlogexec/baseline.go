package backlogexec

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// CloseVersion and CloseCommit identify the published Backlogit release
// exercised by shipment-close integration tests.
const (
	CloseVersion = "1.13.0"
	CloseCommit  = "2e0de25"

	// CustomWindowsAMD64Commit is the supported custom Windows build's commit.
	CustomWindowsAMD64Commit = "5d47e8d"

	// PublishedWindowsAMD64SHA256 also identifies the bootstrap copy created by Backlogit init.
	PublishedWindowsAMD64SHA256 = "62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0"
)

type certifiedBuild struct {
	goos, goarch, commit, sha256 string
}

// certifiedCloseBuilds lists every executable digest trusted to run or to be copied beside a backlog. The
// published v1.13.0 rows mirror the pins that provisioning installs (internal/deploy); a test keeps them equal.
var certifiedCloseBuilds = []certifiedBuild{
	{"darwin", "amd64", CloseCommit, "bdd5503fa5ed320f703938118b1d84a74cc0049aa44d8195bee942f631150bab"},
	{"darwin", "arm64", CloseCommit, "e2de482fe4e2bd88d50a41a397221ef1eee0edc84b9d4e8a0936b95baf31a5e8"},
	{"linux", "amd64", CloseCommit, "b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9"},
	{"linux", "arm64", CloseCommit, "48a36e172c3aaa907a870ce912fd846d0ac16bb0d157eaa5073667743a659878"},
	{"windows", "amd64", CloseCommit, PublishedWindowsAMD64SHA256},
	{"windows", "arm64", CloseCommit, "b340d59f0d188daa67d1370979154d36c7f5dbaf35a1b48cbdd3700a1f133209"},
	{"windows", "amd64", CustomWindowsAMD64Commit, "46974ea86852ea50c5e106b41dc7c773b27fbac4ba9b96d7a4f233084c386b27"},
}

var (
	extraCertifiedMu sync.Mutex
	extraCertified   []certifiedBuild
)

// RegisterCertifiedBuildForTest trusts a fixture executable digest for the current platform until the returned
// function runs. It panics outside a test binary so production code cannot widen the trusted table.
func RegisterCertifiedBuildForTest(commit, sha256Hex string) func() {
	if !testing.Testing() {
		panic("backlogexec: RegisterCertifiedBuildForTest is test-only")
	}
	build := certifiedBuild{runtime.GOOS, runtime.GOARCH, commit, strings.ToLower(sha256Hex)}
	extraCertifiedMu.Lock()
	extraCertified = append(extraCertified, build)
	extraCertifiedMu.Unlock()
	return func() {
		extraCertifiedMu.Lock()
		defer extraCertifiedMu.Unlock()
		for i, b := range extraCertified {
			if b == build {
				extraCertified = append(extraCertified[:i], extraCertified[i+1:]...)
				return
			}
		}
	}
}

func trustedBuilds() []certifiedBuild {
	extraCertifiedMu.Lock()
	defer extraCertifiedMu.Unlock()
	return append(append([]certifiedBuild(nil), certifiedCloseBuilds...), extraCertified...)
}

// IsTrustedCloseDigest reports whether digest is any certified close build on any platform.
func IsTrustedCloseDigest(digest string) bool {
	digest = strings.ToLower(strings.TrimSpace(digest))
	for _, build := range trustedBuilds() {
		if digest != "" && build.sha256 == digest {
			return true
		}
	}
	return false
}

// CloseBaselineSupported reports whether shipment close is certified on this platform.
func CloseBaselineSupported() bool {
	return certifiedCloseBuild(runtime.GOOS, runtime.GOARCH, CloseCommit)
}

func certifiedCloseBuild(goos, goarch, commit string) bool {
	return goarch == "amd64" && ((goos == "linux" && commit == CloseCommit) ||
		(goos == "windows" && (commit == CloseCommit || commit == CustomWindowsAMD64Commit)))
}

// VerifyCloseBaseline rejects untested engine versions and source revisions.
func VerifyCloseBaseline(version, commit string) error {
	if !CloseBaselineSupported() {
		return fmt.Errorf("shipment close has no certified Backlogit build for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if strings.TrimPrefix(strings.TrimSpace(version), "v") != CloseVersion ||
		!certifiedCloseBuild(runtime.GOOS, runtime.GOARCH, strings.TrimSpace(commit)) {
		return fmt.Errorf("shipment close requires workspace Backlogit v%s (published build %s); found %q (%q)", CloseVersion, CloseCommit, version, commit)
	}
	return nil
}

// VerifyCloseBuild admits an executable only when its self-reported version and commit are certified and its
// SHA-256 is the trusted digest of that commit's build for this platform; a self-report alone proves nothing.
func VerifyCloseBuild(version, commit, executableSHA256 string) error {
	if err := VerifyCloseBaseline(version, commit); err != nil {
		return err
	}
	commit = strings.TrimSpace(commit)
	digest := strings.ToLower(strings.TrimSpace(executableSHA256))
	for _, build := range trustedBuilds() {
		if build.goos == runtime.GOOS && build.goarch == runtime.GOARCH && build.commit == commit && digest != "" && build.sha256 == digest {
			return nil
		}
	}
	return fmt.Errorf("shipment close refuses a workspace Backlogit executable whose SHA-256 %q is not a certified build for %s/%s commit %s",
		executableSHA256, runtime.GOOS, runtime.GOARCH, commit)
}

// IsEngineBootstrapCopy reports whether the file at path, an ignored backlog-root backlogit executable, is a
// copy of a trusted engine: a certified close build or the workspace-pinned executable (pinnedSHA), by digest.
func IsEngineBootstrapCopy(path, pinnedSHA string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	pinned := strings.TrimSpace(pinnedSHA)
	return IsTrustedCloseDigest(digest) || (pinned != "" && strings.EqualFold(digest, pinned)), nil
}
