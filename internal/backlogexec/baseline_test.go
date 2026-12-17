package backlogexec

import (
	"runtime"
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
