//go:build !windows

package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestApplyLinkedDeliberationDispositionsRealRemoveFailureRollsBackArchiveCopyUnix drives the remove failure through
// the real filesystem (a read-only queue/ directory) instead of the seam. Structural/unix-only: os.Remove on a file
// in a read-only directory fails on POSIX but not on Windows, so it is compile-checked on Windows (GOOS=linux go vet)
// and only runs on non-root POSIX hosts.
func TestApplyLinkedDeliberationDispositionsRealRemoveFailureRollsBackArchiveCopyUnix(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	f := applyFixture(t)
	queueDir := filepath.Join(f.root, "queue")
	if err := os.Chmod(queueDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(queueDir, 0o755) })

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatalf("a remove failure must be surfaced on the entry, not returned as an error: %v", err)
	}
	e, ok := applyEntry(t, plan, "100-DL")
	if !ok || e.Action != DeliberationActionApplyFailed || !strings.Contains(e.Reason, "remove") {
		t.Errorf("want an apply_failed entry naming the remove failure, got %+v (found=%v)", e, ok)
	}
	if _, err := os.Stat(filepath.Join(f.root, "archive", "100-DL.md")); !os.IsNotExist(err) {
		t.Errorf("the archive copy must be rolled back (stat err=%v)", err)
	}
}
