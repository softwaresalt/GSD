package backlogroot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSingleAndDualRoots(t *testing.T) {
	tmp := t.TempDir()

	// Neither root present -> returns UnavailableError
	_, err := Resolve(tmp, map[string]string{})
	if err == nil {
		t.Fatalf("expected UnavailableError when neither exists")
	}

	// Only .backlogit present
	blDir := filepath.Join(tmp, ".backlogit")
	if err := os.Mkdir(blDir, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Resolve(tmp, map[string]string{})
	if err != nil || filepath.Base(r) != ".backlogit" {
		t.Fatalf("expected .backlogit, got %q, %v", r, err)
	}

	// Both .backlog and .backlogit present -> Ambiguous error without override
	bDir := filepath.Join(tmp, ".backlog")
	if err := os.Mkdir(bDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = Resolve(tmp, map[string]string{})
	if err == nil {
		t.Fatal("expected UnavailableError on dual roots without override")
	}
	uErr, ok := err.(*UnavailableError)
	if !ok || !uErr.Ambiguous {
		t.Fatalf("expected Ambiguous UnavailableError, got %T: %v", err, err)
	}

	// Override resolves ambiguity
	r, err = Resolve(tmp, map[string]string{OverrideEnv: ".backlog"})
	if err != nil || filepath.Base(r) != ".backlog" {
		t.Fatalf("expected override .backlog to resolve, got %q, %v", r, err)
	}
}

func TestValidateOverrideRejectsUnsafeValues(t *testing.T) {
	tmp := t.TempDir()
	cases := []struct {
		val     string
		wantSub string
	}{
		{"", "is set but empty"},
		{"foo\x00bar", "contains a NUL byte"},
		{"/abs", "must be one of .backlog, .backlogit"},
		{"../.backlog", "must be one of .backlog, .backlogit"},
		{".backlog/queue", "must be one of .backlog, .backlogit"},
		{".custom", "must be one of .backlog, .backlogit"},
	}
	for _, tc := range cases {
		_, err := Resolve(tmp, map[string]string{OverrideEnv: tc.val})
		if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
			t.Errorf("override %q: expected error containing %q, got %v", tc.val, tc.wantSub, err)
		}
	}
}
