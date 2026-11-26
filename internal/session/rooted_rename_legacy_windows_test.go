//go:build !go1.25 && windows

package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRootedRenameWindowsUsesPinnedHandlesAndReplaces(t *testing.T) {
	base := t.TempDir()
	rootPath := filepath.Join(base, "runtime")
	otherPath := filepath.Join(base, "cwd")
	if err := os.Mkdir(rootPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(otherPath, 0o700); err != nil {
		t.Fatal(err)
	}
	const source = "lease.json.tmp"
	const target = "lease.json"
	const staged = `{"shipment":"new"}`
	if err := os.WriteFile(filepath.Join(rootPath, source), []byte(staged), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootPath, target), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	t.Chdir(otherPath)

	if err := rootedRename(root, source, target); err != nil {
		t.Fatalf("rootedRename: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(rootPath, target))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != staged {
		t.Fatalf("target content = %q, want %q", got, staged)
	}
	if _, err := os.Stat(filepath.Join(rootPath, source)); !os.IsNotExist(err) {
		t.Fatalf("source still exists after rename: %v", err)
	}
}

func TestRootedRenameWindowsRejectsRootReplacementRedirection(t *testing.T) {
	base := t.TempDir()
	rootPath := filepath.Join(base, "runtime")
	pinnedPath := filepath.Join(base, "runtime-pinned")
	replacementPath := filepath.Join(base, "runtime-replacement")
	if err := os.Mkdir(pinnedPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(replacementPath, 0o700); err != nil {
		t.Fatal(err)
	}
	const target = "lease.json"
	const original = `{"shipment":"original"}`
	if err := os.WriteFile(filepath.Join(pinnedPath, target), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	const replacement = "replacement"
	if err := os.WriteFile(filepath.Join(replacementPath, target), []byte(replacement), 0o600); err != nil {
		t.Fatal(err)
	}
	linkRoot := func(targetPath string) {
		t.Helper()
		output, err := exec.Command("cmd", "/c", "mklink", "/J", rootPath, targetPath).CombinedOutput()
		if err != nil {
			t.Fatalf("create root junction: %v: %s", err, output)
		}
	}
	linkRoot(pinnedPath)
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	previousHook := rootedRenameWindowsPreCommitHook
	rootedRenameWindowsPreCommitHook = func() {
		if err := os.Remove(rootPath); err != nil {
			t.Fatalf("remove root junction: %v", err)
		}
		linkRoot(replacementPath)
	}
	t.Cleanup(func() { rootedRenameWindowsPreCommitHook = previousHook })

	const updated = `{"shipment":"new"}`
	if err := writeRootedFile(root, target, []byte(updated), 0o600); err != nil {
		t.Fatalf("writeRootedFile after root replacement: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(replacementPath, target))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != replacement {
		t.Fatalf("replacement root content = %q, want %q", got, replacement)
	}
	got, err = os.ReadFile(filepath.Join(pinnedPath, target))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != updated {
		t.Fatalf("pinned root content = %q, want %q", got, updated)
	}
	entries, err := os.ReadDir(pinnedPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != target {
		t.Fatalf("pinned root entries after rejected rename = %v, want only %q", entries, target)
	}
}
