package ops

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtomicWriteFile_CreatesAndReplaces(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := AtomicWriteFile(p, []byte("one"), 0o600); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := AtomicWriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatalf("replace: %v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "two" {
		t.Fatalf("content = %q, want two", got)
	}
}

func TestAtomicWriteFunc_InterruptedWriteLeavesPreviousContentIntact(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := os.WriteFile(p, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("simulated interruption")
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		if _, werr := w.Write([]byte("partial-")); werr != nil {
			return werr
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapped interruption", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "previous" {
		t.Fatalf("previous content damaged: %q", got)
	}
	assertNoTempFiles(t, dir, 1)
}

func TestAtomicWriteFunc_InterruptedFirstWriteLeavesNoDestination(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "new.json")
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		_, _ = w.Write([]byte(`{"partial":`))
		return errors.New("interrupted")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if _, serr := os.Stat(p); !os.IsNotExist(serr) {
		t.Fatalf("destination must not exist after failed first write, stat err = %v", serr)
	}
	assertNoTempFiles(t, dir, 0)
}

func TestAtomicWriteFunc_ReaderNeverObservesPartialFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := os.WriteFile(p, []byte("old-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		_, _ = w.Write([]byte("new-"))
		// Mid-write the destination must still be the complete old file.
		got, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if string(got) != "old-content" {
			t.Errorf("reader observed %q mid-write", got)
		}
		_, _ = w.Write([]byte("content"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "new-content" {
		t.Fatalf("final = %q", got)
	}
}

func TestAtomicWriteFile_TempFileCreatedInDestinationDirectory(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	var tempDir string
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		f, ok := w.(interface{ Name() string })
		if !ok {
			t.Fatal("writer must expose the temp file Name() for containment assertions")
		}
		tempDir = filepath.Dir(f.Name())
		_, werr := w.Write([]byte("x"))
		return werr
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(tempDir) != filepath.Clean(dir) {
		t.Fatalf("temp dir %q != destination dir %q", tempDir, dir)
	}
}

func TestAtomicWriteFile_MissingDirectoryFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nope", "a.json")
	if err := AtomicWriteFile(p, []byte("x"), 0o600); err == nil {
		t.Fatal("expected error for missing destination directory")
	}
}

// Regression pinned to the two OBSERVED torn checkpoint records. A non-atomic
// writer truncated them at exactly their file length. Simulate the same
// interruption through the atomic writer: the destination never holds a prefix.
func TestAtomicWriteFunc_TornCheckpointRegressions(t *testing.T) {
	cases := []struct {
		name   string
		length int
		cutAt  string
	}{
		{"checkpoint-20260821-203531.json", 4975, `"context"`},
		{"checkpoint-20260901-002917.json", 5445, `"progress"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, tc.name)
			full := `{"schema_version":1,"agent":"ship",` + tc.cutAt + `:{"pad":"` + strings.Repeat("x", tc.length) + `"}}`
			if err := AtomicWriteFile(p, []byte(`{"schema_version":1,"agent":"ship"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
				// Interrupted at exactly the observed truncation length.
				if _, werr := w.Write([]byte(full)[:tc.length]); werr != nil {
					return werr
				}
				return errors.New("process killed mid-write")
			})
			if err == nil {
				t.Fatal("expected interruption error")
			}
			got, _ := os.ReadFile(p)
			if !bytes.Equal(got, []byte(`{"schema_version":1,"agent":"ship"}`)) {
				t.Fatalf("destination holds a torn/partial record (%d bytes)", len(got))
			}
			assertNoTempFiles(t, dir, 1)
		})
	}
}

func assertNoTempFiles(t *testing.T, dir string, wantEntries int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != wantEntries {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("dir entries = %v, want %d (temp file leaked)", names, wantEntries)
	}
}
