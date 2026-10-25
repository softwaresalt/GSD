package bundle

import (
	"path/filepath"
	"runtime"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestBuildAndOpenZipBundleWithoutUnpacking(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, DefaultBundleFilename)

	res, err := BuildZip(root, zipPath)
	if err != nil {
		t.Fatalf("BuildZip failed: %v", err)
	}
	if res.FileCount < 200 || res.TotalBytes == 0 || len(res.SHA256) != 64 {
		t.Fatalf("unexpected BuildZip result: %+v", res)
	}

	// Open directly from zipPath AND from tmp directory (which has ONLY gsd-assets.zip and no unpacked files!)
	for _, src := range []string{zipPath, tmp} {
		b, err := Open(src)
		if err != nil {
			t.Fatalf("Open(%s) failed: %v", src, err)
		}
		if !b.IsZip() {
			t.Fatalf("expected IsZip() == true for %s", src)
		}
		if !b.Exists("templates/harness-config.yaml.tmpl") {
			t.Fatalf("expected templates/harness-config.yaml.tmpl in zip bundle")
		}
		if !b.Exists("schemas/harness-config.schema.json") {
			t.Fatalf("expected schemas/harness-config.schema.json in zip bundle")
		}
		raw, err := b.ReadFile("templates/harness-config.yaml.tmpl")
		if err != nil || len(raw) == 0 {
			t.Fatalf("ReadFile from zip failed: %v", err)
		}
		list, err := b.List("schemas")
		if err != nil || len(list) < 25 {
			t.Fatalf("expected >= 25 schemas in zip bundle, got %d (%v)", len(list), err)
		}
		_ = b.Close()
	}

	// Directory mode fallback on repo root
	dirBundle, err := Open(root)
	if err != nil {
		t.Fatalf("Open(root) failed: %v", err)
	}
	defer func() { _ = dirBundle.Close() }()
	if dirBundle.IsZip() {
		t.Fatalf("expected IsZip() == false for unpacked repo root")
	}
	if !dirBundle.Exists("AGENTS.md") || dirBundle.Exists("nonexistent/file.txt") {
		t.Fatalf("unexpected Exists() behavior in directory mode")
	}
	if _, err := dirBundle.ReadFile("../outside.txt"); err == nil {
		t.Fatalf("expected path traversal rejection in ReadFile")
	}
	dirList, err := dirBundle.List("schemas")
	if err != nil || len(dirList) < 25 {
		t.Fatalf("expected >= 25 schemas in directory mode, got %d (%v)", len(dirList), err)
	}
}
