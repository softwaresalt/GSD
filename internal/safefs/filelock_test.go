package safefs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStampLockOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "owner.lock")
	if err := os.WriteFile(path, []byte(strings.Repeat("stale owner metadata ", 20)), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	released := 0
	if err := stampLockOwner(f, func() { released++ }); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if released != 0 {
		t.Errorf("release called %d times on success", released)
	}
	got, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(got), `{"pid":`) || strings.Contains(string(got), "stale") || !strings.Contains(string(got), `"token"`) {
		t.Errorf("owner metadata not stamped over the old content: %q", got)
	}

	closed, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	released = 0
	if err := stampLockOwner(closed, func() { released++ }); err == nil {
		t.Error("stamping a closed file must fail")
	}
	if released != 1 {
		t.Errorf("release called %d times on failure, want 1", released)
	}
}
