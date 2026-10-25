package harnessread

import (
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
