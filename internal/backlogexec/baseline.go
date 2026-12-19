package backlogexec

import (
	"fmt"
	"runtime"
	"strings"
)

// CloseVersion and CloseCommit identify the published Backlogit release
// exercised by shipment-close integration tests.
const (
	CloseVersion = "1.13.0"
	CloseCommit  = "2e0de25"

	// PublishedWindowsAMD64SHA256 also identifies the bootstrap copy created by Backlogit init.
	PublishedWindowsAMD64SHA256 = "62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0"
)

// CloseBaselineSupported reports whether shipment close is certified on this platform.
func CloseBaselineSupported() bool {
	return certifiedCloseBuild(runtime.GOOS, runtime.GOARCH, CloseCommit)
}

func certifiedCloseBuild(goos, goarch, commit string) bool {
	return goarch == "amd64" && ((goos == "linux" && commit == CloseCommit) ||
		(goos == "windows" && (commit == CloseCommit || commit == "5d47e8d")))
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
