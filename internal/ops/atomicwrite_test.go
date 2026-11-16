package ops

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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

func TestAtomicWriteFile_RefusesSymlinkDestination(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := AtomicWriteFile(link, []byte("replacement"), 0o644); err == nil {
		t.Fatal("AtomicWriteFile replaced a symlink destination")
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink was replaced or removed: %v %v", fi, err)
	}
	if got, _ := os.ReadFile(target); string(got) != "original" {
		t.Fatalf("symlink target modified: %q", got)
	}
	assertNoTempFiles(t, dir, 2)
}

func TestAtomicWriteFile_RefusesNonRegularDestination(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWriteFile(sub, []byte("x"), 0o644); err == nil {
		t.Fatal("AtomicWriteFile accepted a directory destination")
	}
	assertNoTempFiles(t, dir, 1)
}

func TestAtomicWriteFile_ParentSyncFailureIsTypedAndRenameIsCommitted(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := AtomicWriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	var syncedDir, contentAtSync string
	orig := syncParentDir
	t.Cleanup(func() { syncParentDir = orig })
	syncParentDir = func(d string) error {
		syncedDir = d
		b, _ := os.ReadFile(p)
		contentAtSync = string(b)
		return fmt.Errorf("disk on fire")
	}
	err := AtomicWriteFile(p, []byte("new"), 0o644)
	if !errors.Is(err, ErrAtomicWriteParentSync) {
		t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
	}
	if filepath.Clean(syncedDir) != filepath.Clean(dir) {
		t.Fatalf("synced %q, want parent %q", syncedDir, dir)
	}
	if contentAtSync != "new" {
		t.Fatalf("parent sync ran before the rename took effect (content %q)", contentAtSync)
	}
	if got, _ := os.ReadFile(p); string(got) != "new" {
		t.Fatalf("committed content = %q, want new", got)
	}
	assertNoTempFiles(t, dir, 1)
}

func TestSyncDirectory(t *testing.T) {
	if err := syncDirectory(t.TempDir()); err != nil {
		t.Fatalf("sync of an existing directory failed: %v", err)
	}
	if runtime.GOOS == "windows" {
		return // directory fsync is a no-op on Windows
	}
	if err := syncDirectory(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("sync of a missing directory reported success")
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

func TestAtomicWriteFile_RetriesTransientAccessDeniedOnExistingWritableDestination(t *testing.T) {
	t.Run("retries_and_succeeds_on_existing_writable_zip", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "gsd-assets.zip")
		if err := os.WriteFile(p, []byte("old-zip"), 0o644); err != nil {
			t.Fatal(err)
		}

		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			if attempts <= 3 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrPermission}
			}
			return orig(src, dst)
		}

		if err := AtomicWriteFile(p, []byte("new-zip"), 0o644); err != nil {
			t.Fatalf("AtomicWriteFile failed after transient errors: %v", err)
		}
		if attempts != 4 {
			t.Fatalf("attempts = %d, want 4", attempts)
		}
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "new-zip" {
			t.Fatalf("content = %q, want new-zip", got)
		}
		assertNoTempFiles(t, dir, 1)
	})

	t.Run("invokes_beforeRename_every_attempt_and_aborts_on_cas_loss", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "cas.txt")
		if err := os.WriteFile(p, []byte("v1"), 0o644); err != nil {
			t.Fatal(err)
		}

		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		renameAttempts := 0
		renameFile = func(src, dst string) error {
			renameAttempts++
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrPermission}
		}

		beforeAttempts := 0
		casLost := errors.New("cas digest mismatch during backoff")
		err := atomicWriteNormalizedChecked(p, []byte("v2"), 0o644, func() error {
			beforeAttempts++
			if beforeAttempts == 2 {
				_ = os.WriteFile(p, []byte("concurrent-edit"), 0o644)
				return casLost
			}
			return nil
		})
		if !errors.Is(err, casLost) {
			t.Fatalf("err = %v, want %v", err, casLost)
		}
		if beforeAttempts != 2 {
			t.Fatalf("beforeAttempts = %d, want 2", beforeAttempts)
		}
		if renameAttempts != 1 {
			t.Fatalf("renameAttempts = %d, want 1 (must abort before second rename)", renameAttempts)
		}
		got, _ := os.ReadFile(p)
		if string(got) != "concurrent-edit" {
			t.Fatalf("content = %q, want concurrent-edit untouched", got)
		}
		assertNoTempFiles(t, dir, 1)
	})

	t.Run("no_retry_on_missing_or_readonly_or_non_permission", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			setup   func(t *testing.T, p string)
			retErr  error
			entries int
		}{
			{
				name:    "missing_destination",
				setup:   func(t *testing.T, p string) {},
				retErr:  fs.ErrPermission,
				entries: 0,
			},
			{
				name: "readonly_destination",
				setup: func(t *testing.T, p string) {
					if err := os.WriteFile(p, []byte("locked"), 0o644); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(p, 0o444); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
				},
				retErr:  fs.ErrPermission,
				entries: 1,
			},
			{
				name: "non_permission_error",
				setup: func(t *testing.T, p string) {
					if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
						t.Fatal(err)
					}
				},
				retErr:  fs.ErrNotExist,
				entries: 1,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "target.txt")
				tc.setup(t, p)

				orig := renameFile
				t.Cleanup(func() { renameFile = orig })
				attempts := 0
				renameFile = func(src, dst string) error {
					attempts++
					return &os.LinkError{Op: "rename", Old: src, New: dst, Err: tc.retErr}
				}

				err := AtomicWriteFile(p, []byte("new"), 0o644)
				if !errors.Is(err, tc.retErr) {
					t.Fatalf("err = %v, want %v", err, tc.retErr)
				}
				if attempts != 1 {
					t.Fatalf("attempts = %d, want 1 (no retry)", attempts)
				}
				assertNoTempFiles(t, dir, tc.entries)
			})
		}
	})

	t.Run("exhausts_retry_budget_after_6_attempts", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "always-locked.zip")
		if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}

		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrPermission}
		}

		err := AtomicWriteFile(p, []byte("new"), 0o644)
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("err = %v, want fs.ErrPermission", err)
		}
		if attempts != 6 {
			t.Fatalf("attempts = %d, want 6", attempts)
		}
		assertNoTempFiles(t, dir, 1)
	})
}

func TestClassifyAndNormalizeManagedTextBytes_R11R12Contract(t *testing.T) {
	classCases := []struct {
		name   string
		path   string
		sample []byte
		want   ManagedTextClass
	}{
		{name: "patch_unmanaged_with_nul", path: "diffs/change.patch", sample: []byte{0x00, 0xff, 'a'}, want: ManagedTextUnmanaged},
		{name: "raw_unmanaged_with_invalid_utf8", path: "fixtures/bad.raw", sample: []byte{0xff, 0xfe, 0x00}, want: ManagedTextUnmanaged},
		{name: "golden_unmanaged", path: "testdata/out.golden", sample: []byte("hello\r\n"), want: ManagedTextUnmanaged},
		{name: "archive_checkpoints_unmanaged", path: ".backlogit/archive/checkpoints/cp.json", sample: []byte("{}"), want: ManagedTextUnmanaged},
		{name: "git_dir_unmanaged", path: ".git/HEAD", sample: []byte("ref: refs/heads/main\n"), want: ManagedTextUnmanaged},
		{name: "vendor_dir_unmanaged", path: "vendor/pkg/a.go", sample: []byte("package pkg\n"), want: ManagedTextUnmanaged},
		{name: "binary_ext_exe", path: "tool/gsd.exe", sample: []byte("MZ"), want: ManagedTextBinaryRaw},
		{name: "binary_nul_in_md", path: "docs/weird.md", sample: []byte("abc\x00def"), want: ManagedTextBinaryRaw},
		{name: "binary_invalid_utf8_in_go", path: "internal/bad.go", sample: []byte{0xff, 0xfe, 0xfd}, want: ManagedTextBinaryRaw},
		{name: "bat_crlf_exception", path: "scripts/build.bat", sample: []byte("@echo off\r\n"), want: ManagedTextCRLFException},
		{name: "cmd_crlf_exception", path: "scripts/RUN.CMD", sample: []byte("@echo off\n"), want: ManagedTextCRLFException},
		{name: "managed_lf_go", path: "internal/ops/atomicwrite.go", sample: []byte("package ops\n"), want: ManagedTextLF},
		{name: "managed_lf_md", path: "docs/README.md", sample: []byte("# Title"), want: ManagedTextLF},
		{name: "managed_lf_8k_split_utf8", path: "docs/utf8.md", sample: append(bytes.Repeat([]byte("a"), 8191), 0xc3), want: ManagedTextLF},
		{name: "binary_nul_after_8k_in_md", path: "docs/large-nul.md", sample: append(bytes.Repeat([]byte("a\n"), 5000), 0x00, 'x'), want: ManagedTextBinaryRaw},
		{name: "binary_invalid_utf8_after_8k_in_go", path: "internal/large-bad.go", sample: append(bytes.Repeat([]byte("a\n"), 5000), 0xff, 0xfe), want: ManagedTextBinaryRaw},
	}
	for _, tc := range classCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyManagedTextForPath(tc.path, tc.sample); got != tc.want {
				t.Fatalf("ClassifyManagedTextForPath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
	for _, binPost8k := range [][]byte{
		append(bytes.Repeat([]byte("a\r\n"), 4000), 0x00, 'z'),
		append(bytes.Repeat([]byte("a\r\n"), 4000), 0xff, 0xfe),
	} {
		got := NormalizeManagedTextBytesForPath("docs/post8k.md", binPost8k)
		if !bytes.Equal(got, binPost8k) {
			t.Fatalf("NormalizeManagedTextBytesForPath mutated >8KiB binary/non-UTF-8 buffer")
		}
	}

	normCases := []struct {
		name string
		path string
		in   []byte
		want []byte
	}{
		{name: "lf_bom_crlf_lonecr_no_eof_nl", path: "docs/a.md", in: []byte("\xef\xbb\xbfone\r\ntwo\rthree"), want: []byte("one\ntwo\nthree\n")},
		{name: "lf_surplus_trailing_lf", path: "docs/a.md", in: []byte("text\n\n"), want: []byte("text\n")},
		{name: "lf_surplus_trailing_crlf", path: "docs/a.md", in: []byte("text\r\n\r\n"), want: []byte("text\n")},
		{name: "lf_only_newlines", path: "docs/a.md", in: []byte("\n\n"), want: []byte("\n")},
		{name: "lf_empty", path: "docs/a.md", in: []byte{}, want: []byte{}},
		{name: "lf_bom_only", path: "docs/a.md", in: []byte("\xef\xbb\xbf"), want: []byte{}},
		{name: "crlf_exception_bom_and_lf", path: "scripts/a.bat", in: []byte("\xef\xbb\xbfa\nb\rc"), want: []byte("a\r\nb\r\nc\r\n")},
		{name: "crlf_exception_surplus_crlf", path: "scripts/a.cmd", in: []byte("text\r\n\r\n"), want: []byte("text\r\n")},
		{name: "crlf_exception_surplus_lf", path: "scripts/a.bat", in: []byte("text\n\n"), want: []byte("text\r\n")},
		{name: "crlf_exception_only_newlines", path: "scripts/a.bat", in: []byte("\r\n\r\n"), want: []byte("\r\n")},
		{name: "unmanaged_raw_untouched", path: "fixtures/a.raw", in: []byte("\xef\xbb\xbfa\r\nb\n\n"), want: []byte("\xef\xbb\xbfa\r\nb\n\n")},
		{name: "binary_untouched", path: "docs/a.png", in: []byte("\xef\xbb\xbfa\r\n\x00"), want: []byte("\xef\xbb\xbfa\r\n\x00")},
	}
	for _, tc := range normCases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeManagedTextBytesForPath(tc.path, tc.in)
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("NormalizeManagedTextBytesForPath(%q, %q) = %q, want %q", tc.path, tc.in, got, tc.want)
			}
		})
	}
}

func TestAtomicWriteManagedText_ProducerBoundary(t *testing.T) {
	dir := t.TempDir()

	mdPath := filepath.Join(dir, "doc.md")
	if err := AtomicWriteManagedText(mdPath, []byte("\xef\xbb\xbfline1\r\nline2\rline3\n\n"), 0o644); err != nil {
		t.Fatalf("AtomicWriteManagedText(.md): %v", err)
	}
	gotMD, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "line1\nline2\nline3\n"; string(gotMD) != want {
		t.Fatalf("md = %q, want %q", gotMD, want)
	}

	batPath := filepath.Join(dir, "run.bat")
	if err := AtomicWriteManagedText(batPath, []byte("\xef\xbb\xbf@echo off\necho hi\n\n"), 0o644); err != nil {
		t.Fatalf("AtomicWriteManagedText(.bat): %v", err)
	}
	gotBat, err := os.ReadFile(batPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "@echo off\r\necho hi\r\n"; string(gotBat) != want {
		t.Fatalf("bat = %q, want %q", gotBat, want)
	}

	rawPath := filepath.Join(dir, "keep.raw")
	rawBytes := []byte("\xef\xbb\xbfraw\r\n\r\n")
	if err := AtomicWriteManagedText(rawPath, rawBytes, 0o644); err != nil {
		t.Fatalf("AtomicWriteManagedText(.raw): %v", err)
	}
	gotRaw, err := os.ReadFile(rawPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotRaw, rawBytes) {
		t.Fatalf("raw = %q, want untouched %q", gotRaw, rawBytes)
	}

	// Absolute destination under an unmanaged workspace-relative path must keep unmanaged bytes when relPath is supplied.
	ws := t.TempDir()
	for _, rel := range []string{"vendor/file.txt", "build/docs/summary.md"} {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		unmanaged := []byte("\xef\xbb\xbfkeep\r\nunmanaged")
		if err := AtomicWriteManagedTextForRelPath(abs, rel, unmanaged, 0o644); err != nil {
			t.Fatalf("AtomicWriteManagedTextForRelPath(%q): %v", rel, err)
		}
		got, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, unmanaged) {
			t.Fatalf("%s normalized unmanaged bytes: got %q, want %q", rel, got, unmanaged)
		}
	}
}
