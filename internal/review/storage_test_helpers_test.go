package review

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func makeJunction(t *testing.T, link, target string) bool {
	t.Helper()
	if runtime.GOOS != "windows" {
		return false
	}
	return exec.Command("cmd", "/c", "mklink", "/J", link, target).Run() == nil
}

func linkDirOrSkip(t *testing.T, link, target string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil && !makeJunction(t, link, target) {
		t.Skipf("cannot create symlink or junction: %v", err)
	}
}

func enableConcreteWindowsErrnoForTest(t *testing.T) {
	t.Helper()
	original := concreteWindowsErrnoEnabled
	concreteWindowsErrnoEnabled = true
	t.Cleanup(func() { concreteWindowsErrnoEnabled = original })
}
