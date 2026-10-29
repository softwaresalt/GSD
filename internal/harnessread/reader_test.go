package harnessread

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenReaderAndReadBytesContainmentAndLimits(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "sub", "hello.txt"), []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".gsd", "manifest.yaml"), []byte("schema_version: 1.1.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := OpenReader(tmp, nil)
	if err != nil {
		t.Fatalf("OpenReader failed: %v", err)
	}

	res := r.ReadBytes(TrustRootWorkspace, "sub/hello.txt")
	if res.Error != "" || string(res.Data) != "hello world" {
		t.Fatalf("unexpected ReadBytes result: %+v", res)
	}

	ahRes := r.ReadBytes(TrustRootGSD, "manifest.yaml")
	if ahRes.Error != "" || string(ahRes.Data) != "schema_version: 1.1.0\n" {
		t.Fatalf("unexpected gsd ReadBytes result: %+v", ahRes)
	}

	// Lexical rejections
	badPaths := []string{
		"",
		"/abs.txt",
		"\\abs.txt",
		"../escape.txt",
		"sub/../escape.txt",
		"C:drive.txt",
		"CON.txt",
		"NUL",
		"COM1.log",
		"LPT9",
		"trailing.",
		"trailing ",
		"ctrl\x00char",
	}
	for _, bp := range badPaths {
		br := r.ReadBytes(TrustRootWorkspace, bp)
		if br.Error != ErrLexicalInvalid || br.Path != "<redacted>" {
			t.Errorf("expected LEXICAL_INVALID with <redacted> for %q, got %+v", bp, br)
		}
	}

	// File count limit
	limReader, err := OpenReader(tmp, &ReadLimits{MaxFiles: 1, MaxFileBytes: 100, MaxTotalBytes: 100})
	if err != nil {
		t.Fatal(err)
	}
	_ = limReader.ReadBytes(TrustRootWorkspace, "sub/hello.txt")
	second := limReader.ReadBytes(TrustRootWorkspace, "sub/hello.txt")
	if second.Error != ErrFileCountLimit {
		t.Fatalf("expected FILE_COUNT_LIMIT on 2nd read, got %+v", second)
	}

	// File size limit
	sizeReader, _ := OpenReader(tmp, &ReadLimits{MaxFiles: 10, MaxFileBytes: 5, MaxTotalBytes: 100})
	tooBig := sizeReader.ReadBytes(TrustRootWorkspace, "sub/hello.txt")
	if tooBig.Error != ErrFileSizeLimit {
		t.Fatalf("expected FILE_SIZE_LIMIT, got %+v", tooBig)
	}
}

func writeHomeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSetGSDHomeRebindZipToDirectoryClearsArchiveBinding(t *testing.T) {
	ws := t.TempDir()
	dirHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirHome, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirHome, "templates", "a.tmpl"), []byte("dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipHome := filepath.Join(t.TempDir(), "gsd-assets.zip")
	writeHomeZip(t, zipHome, map[string]string{"templates/a.tmpl": "zip"})
	r, err := OpenReader(ws, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.SetGSDHome(zipHome)
	if res := r.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); string(res.Data) != "zip" {
		t.Fatalf("expected zip content, got %+v", res)
	}
	r.SetGSDHome(dirHome)
	if err := os.Remove(zipHome); err != nil {
		t.Fatal(err)
	}
	if res := r.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); res.Error != "" || string(res.Data) != "dir" {
		t.Fatalf("expected directory content after rebind, got %+v", res)
	}
}

func TestGSDHomeRootDirAndZipWithLimits(t *testing.T) {
	ws := t.TempDir()
	dirHome := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirHome, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirHome, "templates", "a.tmpl"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipHome := filepath.Join(t.TempDir(), "gsd-assets.zip")
	writeHomeZip(t, zipHome, map[string]string{"templates/a.tmpl": "hello"})

	for name, home := range map[string]string{"dir": dirHome, "zip": zipHome} {
		r, err := OpenReader(ws, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.SetGSDHome(home)
		if res := r.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); res.Error != "" || string(res.Data) != "hello" {
			t.Errorf("%s: unexpected result %+v", name, res)
		}
		if res := r.ReadBytes(TrustRootGSDHome, "templates/missing.tmpl"); res.Error != ErrPathNotFound {
			t.Errorf("%s: expected PATH_NOT_FOUND, got %+v", name, res)
		}
		if res := r.ReadBytes(TrustRootGSDHome, "../x"); res.Error != ErrLexicalInvalid {
			t.Errorf("%s: expected LEXICAL_INVALID, got %+v", name, res)
		}

		sized, _ := OpenReader(ws, &ReadLimits{MaxFiles: 10, MaxFileBytes: 3, MaxTotalBytes: 100})
		sized.SetGSDHome(home)
		if res := sized.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); res.Error != ErrFileSizeLimit {
			t.Errorf("%s: expected FILE_SIZE_LIMIT, got %+v", name, res)
		}
		total, _ := OpenReader(ws, &ReadLimits{MaxFiles: 10, MaxFileBytes: 100, MaxTotalBytes: 8})
		total.SetGSDHome(home)
		_ = total.ReadBytes(TrustRootGSDHome, "templates/a.tmpl")
		if res := total.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); res.Error != ErrTotalSizeLimit {
			t.Errorf("%s: expected TOTAL_SIZE_LIMIT, got %+v", name, res)
		}
		count, _ := OpenReader(ws, &ReadLimits{MaxFiles: 1, MaxFileBytes: 100, MaxTotalBytes: 100})
		count.SetGSDHome(home)
		_ = count.ReadBytes(TrustRootGSDHome, "templates/a.tmpl")
		if res := count.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); res.Error != ErrFileCountLimit {
			t.Errorf("%s: expected FILE_COUNT_LIMIT, got %+v", name, res)
		}
	}

	unbound, _ := OpenReader(ws, nil)
	if res := unbound.ReadBytes(TrustRootGSDHome, "templates/a.tmpl"); res.Error != ErrOutsideTrustRoot {
		t.Errorf("expected OUTSIDE_TRUST_ROOT without home, got %+v", res)
	}
}
