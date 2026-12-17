package backlogexec

import (
	"fmt"
	"runtime"
	"strings"
)

// CloseVersion identifies the tested Backlogit release for shipment close.
const CloseVersion = "1.13.0"

// CloseCommit returns the build identity certified on this platform.
func CloseCommit() string {
	return certifiedCloseCommit(runtime.GOOS, runtime.GOARCH)
}

func certifiedCloseCommit(goos, goarch string) string {
	if goarch != "amd64" {
		return ""
	}
	switch goos {
	case "windows":
		return "5d47e8d"
	case "linux":
		return "2e0de25"
	default:
		return ""
	}
}

// VerifyCloseBaseline rejects untested engine versions and source revisions.
func VerifyCloseBaseline(version, commit string) error {
	want := CloseCommit()
	if want == "" {
		return fmt.Errorf("shipment close has no certified Backlogit build for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if strings.TrimPrefix(strings.TrimSpace(version), "v") != CloseVersion ||
		strings.TrimSpace(commit) != want {
		return fmt.Errorf("shipment close requires workspace Backlogit v%s (%s); found %q (%q)", CloseVersion, want, version, commit)
	}
	return nil
}
