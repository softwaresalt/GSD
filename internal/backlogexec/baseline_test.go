package backlogexec

import (
	"runtime"
	"testing"
)

func TestCertifiedCloseBuildPlatformPairs(t *testing.T) {
	for _, tc := range []struct {
		goos, arch, commit string
		admitted           bool
	}{
		{"windows", "amd64", "2e0de25", true},
		{"windows", "amd64", "5d47e8d", true},
		{"linux", "amd64", "2e0de25", true},
		{"linux", "amd64", "5d47e8d", false},
		{"windows", "amd64", "2e0de250", false},
		{"linux", "amd64", "deadbee", false},
		{"windows", "arm64", "2e0de25", false},
		{"linux", "arm64", "2e0de25", false},
		{"darwin", "amd64", "2e0de25", false},
	} {
		if got := certifiedCloseBuild(tc.goos, tc.arch, tc.commit); got != tc.admitted {
			t.Errorf("%s/%s build %q admitted=%t, want %t", tc.goos, tc.arch, tc.commit, got, tc.admitted)
		}
	}
}

func TestVerifyCloseBaseline(t *testing.T) {
	supported := runtime.GOARCH == "amd64" && (runtime.GOOS == "windows" || runtime.GOOS == "linux")
	if got := CloseBaselineSupported(); got != supported {
		t.Fatalf("support for %s/%s = %t, want %t", runtime.GOOS, runtime.GOARCH, got, supported)
	}
	for _, tc := range []struct {
		version, commit string
		admitted        bool
	}{
		{"1.13.0", "2e0de25", supported},
		{" v1.13.0 ", " 2e0de25 ", supported},
		{"1.13.0", "5d47e8d", runtime.GOOS == "windows" && runtime.GOARCH == "amd64"},
		{"1.13.1", "2e0de25", false},
		{"1.13.0-rc1", "2e0de25", false},
		{"1.13.0", "", false},
	} {
		if err := VerifyCloseBaseline(tc.version, tc.commit); (err == nil) != tc.admitted {
			t.Errorf("version %q build %q admitted=%t, got %v", tc.version, tc.commit, tc.admitted, err)
		}
	}
}
