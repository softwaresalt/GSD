package safefs

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func shortPathOrSkip(t *testing.T, long string) string {
	t.Helper()
	in, err := syscall.UTF16PtrFromString(long)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, syscall.MAX_PATH*4)
	n, err := syscall.GetShortPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		t.Skipf("8.3 short names unavailable: %v", err)
	}
	return syscall.UTF16ToString(buf[:n])
}

func TestUntrustedSuffix_WindowsShortNameAndCaseVariantAncestors(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "A Long Workspace Name", "ws")
	if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	realRoot, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	short := shortPathOrSkip(t, filepath.Join(base, "A Long Workspace Name"))
	if strings.EqualFold(short, filepath.Join(base, "A Long Workspace Name")) {
		t.Skip("8.3 short names are disabled on this volume")
	}
	want := filepath.Join("docs", "file.md")
	for name, ancestor := range map[string]string{
		"short name":   short,
		"case variant": strings.ToUpper(filepath.Join(base, "A Long Workspace Name")),
	} {
		candidate := filepath.Join(ancestor, "ws", "docs", "file.md")
		rest := candidate[len(filepath.VolumeName(candidate)):]
		if got := untrustedSuffix(ws, realRoot, candidate, rest); got != want {
			t.Errorf("%s: untrustedSuffix = %q, want %q", name, got, want)
		}
		if _, err := ResolveContainedPath(ws, candidate); err != nil {
			t.Errorf("%s: ResolveContainedPath(%q) = %v, want accepted", name, candidate, err)
		}
	}
}
