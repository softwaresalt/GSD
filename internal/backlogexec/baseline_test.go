package backlogexec

import "testing"

func TestVerifyCloseBaseline(t *testing.T) {
	for _, tt := range []struct {
		version, commit string
		ok              bool
	}{
		{CloseVersion, CloseCommit, true},
		{"v" + CloseVersion, CloseCommit, true},
		{"1.13.1", CloseCommit, false},
		{CloseVersion + "-rc1", CloseCommit, false},
		{CloseVersion, "deadbee", false},
		{CloseVersion, "", false},
	} {
		if err := VerifyCloseBaseline(tt.version, tt.commit); (err == nil) != tt.ok {
			t.Errorf("version %q (%q), want admitted=%t, got %v", tt.version, tt.commit, tt.ok, err)
		}
	}
}
