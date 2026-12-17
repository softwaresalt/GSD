package backlogexec

import "testing"

func TestVerifyCloseBaseline(t *testing.T) {
	want := CloseCommit()
	for _, tt := range []struct {
		version, commit string
		ok              bool
	}{
		{CloseVersion, want, want != ""},
		{"v" + CloseVersion, want, want != ""},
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
	if windows, linux := certifiedCloseCommit("windows", "amd64"), certifiedCloseCommit("linux", "amd64"); windows != "5d47e8d" || linux != "2e0de25" {
		t.Fatalf("certified identities: Windows=%q Linux=%q", windows, linux)
	}
	if certifiedCloseCommit("darwin", "arm64") != "" || certifiedCloseCommit("linux", "arm64") != "" {
		t.Fatal("untested platforms acquired a certified release")
	}
}
