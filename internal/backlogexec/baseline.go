package backlogexec

import (
	"fmt"
	"runtime"
	"strings"
)

// CloseVersion is the certified Backlogit release version.
const CloseVersion = "1.13.0"

const publishedCloseCommit = "2e0de25"

// CloseBaselineSupported reports whether this platform has a certified
// Backlogit build for close verification.
func CloseBaselineSupported() bool {
	return certifiedCloseBuild(runtime.GOOS, runtime.GOARCH, publishedCloseCommit)
}

func certifiedCloseBuild(goos, arch, commit string) bool {
	return arch == "amd64" && ((goos == "linux" && commit == publishedCloseCommit) ||
		(goos == "windows" && (commit == publishedCloseCommit || commit == "5d47e8d")))
}

// VerifyCloseBaseline verifies that a Backlogit identity is exactly the
// certified build available for close operations on the current platform.
func VerifyCloseBaseline(version, commit string) error {
	normalizedVersion := strings.TrimSpace(version)
	normalizedVersion = strings.TrimPrefix(normalizedVersion, "v")
	normalizedCommit := strings.TrimSpace(commit)
	if !CloseBaselineSupported() {
		return fmt.Errorf("Backlogit %s is not certified for close on %s/%s", CloseVersion, runtime.GOOS, runtime.GOARCH)
	}
	if normalizedVersion != CloseVersion {
		return fmt.Errorf("Backlogit version %q is not the certified close baseline %s", normalizedVersion, CloseVersion)
	}
	if !certifiedCloseBuild(runtime.GOOS, runtime.GOARCH, normalizedCommit) {
		return fmt.Errorf("Backlogit build %q is not certified for close on %s/%s", normalizedCommit, runtime.GOOS, runtime.GOARCH)
	}
	return nil
}
