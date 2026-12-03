package bundle

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeTestZip(t *testing.T, fill func(zw *zip.Writer)) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fill(zw)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), DefaultBundleFilename)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func addZipFile(t *testing.T, zw *zip.Writer, name string, data []byte) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
}

func writeRuntimeExecutableFixture(t *testing.T, p string, goos string, validHeader bool) []byte {
	t.Helper()
	raw := make([]byte, 4096)
	if validHeader {
		switch goos {
		case "windows":
			copy(raw, []byte{'M', 'Z'})
		case "darwin":
			copy(raw, []byte{0xfe, 0xed, 0xfa, 0xcf})
		default:
			copy(raw, []byte{0x7f, 'E', 'L', 'F'})
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	return raw
}

func fixtureSHA256(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// addZipFileDeclared writes a deflated entry whose central-directory uncompressed size is declared,
// independent of the real payload length.
func addZipFileDeclared(t *testing.T, zw *zip.Writer, name string, data []byte, declared uint64) {
	t.Helper()
	var comp bytes.Buffer
	fw, err := flate.NewWriter(&comp, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}
	w, err := zw.CreateRaw(&zip.FileHeader{
		Name:               name,
		Method:             zip.Deflate,
		CRC32:              crc32.ChecksumIEEE(data),
		CompressedSize64:   uint64(comp.Len()),
		UncompressedSize64: declared,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(comp.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func newFixtureZipBundle(t *testing.T) *Bundle {
	t.Helper()
	p := writeTestZip(t, func(zw *zip.Writer) {
		addZipFile(t, zw, "small.txt", []byte("0123456789"))
		addZipFile(t, zw, "empty.txt", nil)
		addZipFileDeclared(t, zw, "declared-huge.txt", []byte("tiny"), 1<<40)
		addZipFileDeclared(t, zw, "declared-over-int64.txt", []byte("tiny"), 1<<63)
		addZipFileDeclared(t, zw, "actual-over-declared.txt", bytes.Repeat([]byte("a"), 100), 4)
		hdr := &zip.FileHeader{Name: "link"}
		hdr.SetMode(os.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("small.txt")); err != nil {
			t.Fatal(err)
		}
	})
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if !b.IsZip() {
		t.Fatal("expected zip bundle")
	}
	return b
}

func newFixtureDirBundle(t *testing.T) *Bundle {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "small.txt"), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "empty.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.IsZip() {
		t.Fatal("expected directory bundle")
	}
	return b
}

type boundedCase struct {
	name        string
	rel         string
	max         int64
	want        string
	wantErr     error
	wantAnyErr  bool
	notTooLarge bool
}

func runBoundedCases(t *testing.T, b *Bundle, cases []boundedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := b.ReadFileBounded(tc.rel, tc.max)
			switch {
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected %v, got %v", tc.wantErr, err)
				}
			case tc.wantAnyErr:
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if string(data) != tc.want {
					t.Fatalf("expected %q, got %q", tc.want, data)
				}
				return
			}
			if tc.notTooLarge && errors.Is(err, ErrEntryTooLarge) {
				t.Fatalf("error must not be ErrEntryTooLarge: %v", err)
			}
			if data != nil {
				t.Fatalf("expected nil data on error, got %d bytes", len(data))
			}
		})
	}
}

func TestBundleReadFileBoundedZip(t *testing.T) {
	b := newFixtureZipBundle(t)
	runBoundedCases(t, b, []boundedCase{
		{name: "within limit", rel: "small.txt", max: 100, want: "0123456789"},
		{name: "exactly at limit", rel: "small.txt", max: 10, want: "0123456789"},
		{name: "one byte over limit", rel: "small.txt", max: 9, wantErr: ErrEntryTooLarge},
		{name: "empty at zero limit", rel: "empty.txt", max: 0, want: ""},
		{name: "non-empty at zero limit", rel: "small.txt", max: 0, wantErr: ErrEntryTooLarge},
		{name: "negative limit", rel: "small.txt", max: -1, wantAnyErr: true, notTooLarge: true},
		{name: "min int64 limit", rel: "small.txt", max: math.MinInt64, wantAnyErr: true, notTooLarge: true},
		{name: "max int64 limit saturates", rel: "small.txt", max: math.MaxInt64, want: "0123456789"},
		{name: "declared size far above limit", rel: "declared-huge.txt", max: 1 << 20, wantErr: ErrEntryTooLarge},
		{name: "declared size above int64", rel: "declared-over-int64.txt", max: math.MaxInt64, wantErr: ErrEntryTooLarge},
		{name: "actual bytes exceed declared size", rel: "actual-over-declared.txt", max: 10, wantAnyErr: true},
		{name: "missing entry", rel: "missing.txt", max: 100, wantErr: os.ErrNotExist},
		{name: "traversal path", rel: "../small.txt", max: 100, wantAnyErr: true},
		{name: "non-regular entry", rel: "link", max: 100, wantErr: os.ErrInvalid},
	})
}

func TestBundleReadFileBoundedDir(t *testing.T) {
	b := newFixtureDirBundle(t)
	runBoundedCases(t, b, []boundedCase{
		{name: "within limit", rel: "small.txt", max: 100, want: "0123456789"},
		{name: "exactly at limit", rel: "small.txt", max: 10, want: "0123456789"},
		{name: "one byte over limit", rel: "small.txt", max: 9, wantErr: ErrEntryTooLarge},
		{name: "empty at zero limit", rel: "empty.txt", max: 0, want: ""},
		{name: "negative limit", rel: "small.txt", max: -1, wantAnyErr: true, notTooLarge: true},
		{name: "max int64 limit saturates", rel: "small.txt", max: math.MaxInt64, want: "0123456789"},
		{name: "missing entry", rel: "missing.txt", max: 100, wantErr: os.ErrNotExist},
		{name: "traversal path", rel: "../small.txt", max: 100, wantAnyErr: true},
		{name: "directory entry", rel: "sub", max: 100, wantErr: os.ErrInvalid},
	})
}

func TestBundleOpenFile(t *testing.T) {
	zb := newFixtureZipBundle(t)
	db := newFixtureDirBundle(t)

	for _, tc := range []struct {
		name         string
		b            *Bundle
		rel          string
		wantSize     int64
		wantContent  string
		wantErr      error
		wantAnyErr   bool
		skipContents bool
	}{
		{name: "zip regular", b: zb, rel: "small.txt", wantSize: 10, wantContent: "0123456789"},
		{name: "zip declared above int64", b: zb, rel: "declared-over-int64.txt", wantErr: ErrEntryTooLarge},
		{name: "zip huge declared size is reported without reading", b: zb, rel: "declared-huge.txt", wantSize: 1 << 40, skipContents: true},
		{name: "zip missing", b: zb, rel: "missing.txt", wantErr: os.ErrNotExist},
		{name: "zip non-regular", b: zb, rel: "link", wantErr: os.ErrInvalid},
		{name: "zip invalid path", b: zb, rel: "../small.txt", wantAnyErr: true},
		{name: "dir regular", b: db, rel: "small.txt", wantSize: 10, wantContent: "0123456789"},
		{name: "dir missing", b: db, rel: "missing.txt", wantErr: os.ErrNotExist},
		{name: "dir non-regular", b: db, rel: "sub", wantErr: os.ErrInvalid},
		{name: "dir invalid path", b: db, rel: "../small.txt", wantAnyErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc, size, err := tc.b.OpenFile(tc.rel)
			if tc.wantErr != nil || tc.wantAnyErr {
				if err == nil {
					_ = rc.Close()
					t.Fatal("expected an error, got nil")
				}
				if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected %v, got %v", tc.wantErr, err)
				}
				if rc != nil {
					t.Fatal("expected nil reader on error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			defer func() { _ = rc.Close() }()
			if size != tc.wantSize {
				t.Fatalf("expected declared size %d, got %d", tc.wantSize, size)
			}
			if tc.skipContents {
				return
			}
			got, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.wantContent {
				t.Fatalf("expected %q, got %q", tc.wantContent, got)
			}
		})
	}
}

func TestBundleReadFileDefaultLimit(t *testing.T) {
	if DefaultMaxBundleFileBytes != 16<<20 {
		t.Fatalf("DefaultMaxBundleFileBytes = %d, want 16 MiB", int64(DefaultMaxBundleFileBytes))
	}
	p := writeTestZip(t, func(zw *zip.Writer) {
		addZipFile(t, zw, "at-limit.bin", make([]byte, DefaultMaxBundleFileBytes))
		addZipFile(t, zw, "over-limit.bin", make([]byte, DefaultMaxBundleFileBytes+1))
	})
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	data, err := b.ReadFile("at-limit.bin")
	if err != nil || int64(len(data)) != DefaultMaxBundleFileBytes {
		t.Fatalf("ReadFile at the default limit: len=%d err=%v", len(data), err)
	}
	data, err = b.ReadFile("over-limit.bin")
	if !errors.Is(err, ErrEntryTooLarge) || data != nil {
		t.Fatalf("ReadFile above the default limit: len=%d err=%v, want ErrEntryTooLarge", len(data), err)
	}
}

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

func newBuildSource(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	for rel, body := range map[string]string{
		"templates/a.tmpl":    "template",
		"schemas/s.json":      "{}",
		".github/agents/x.md": "agent",
		"AGENTS.md":           "agents",
	} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return src
}

func TestBuildZipRefusesSymlinksUnderBundledRoots(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(t.TempDir(), "probe")
	if err := os.Symlink(outside, probe); err != nil {
		t.Skipf("symlink creation not permitted: %v", err)
	}

	type refusal struct {
		setup func(t *testing.T, src string)
		want  string
	}
	cases := map[string]refusal{
		"file link inside a bundled directory": {func(t *testing.T, src string) {
			if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(src, "templates", "leak.tmpl")); err != nil {
				t.Skipf("file symlink creation not permitted: %v", err)
			}
		}, "refusing non-regular file templates/leak.tmpl"},
		"directory link inside a bundled directory": {func(t *testing.T, src string) {
			if err := os.Symlink(outside, filepath.Join(src, "schemas", "linked")); err != nil {
				t.Skipf("directory symlink creation not permitted: %v", err)
			}
		}, "refusing non-regular file schemas/linked"},
		"bundled directory root is a link": {func(t *testing.T, src string) {
			if err := os.RemoveAll(filepath.Join(src, ".github", "agents")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(src, ".github", "agents")); err != nil {
				t.Skipf("directory symlink creation not permitted: %v", err)
			}
		}, "refusing symlink bundled root .github/agents"},
		"bundled file root is a link": {func(t *testing.T, src string) {
			if err := os.Remove(filepath.Join(src, "AGENTS.md")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(src, "AGENTS.md")); err != nil {
				t.Skipf("file symlink creation not permitted: %v", err)
			}
		}, "refusing symlink bundled root AGENTS.md"},
		"ancestor of a bundled root is a link": {func(t *testing.T, src string) {
			if err := os.MkdirAll(filepath.Join(outside, "agents"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(outside, "agents", "x.md"), []byte("leak"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(filepath.Join(src, ".github")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(src, ".github")); err != nil {
				t.Skipf("directory symlink creation not permitted: %v", err)
			}
		}, "refusing symlink ancestor .github of bundled root .github/agents"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			src := newBuildSource(t)
			tc.setup(t, src)
			out := filepath.Join(t.TempDir(), DefaultBundleFilename)
			_, err := BuildZip(src, out)
			if err == nil {
				t.Fatal("BuildZip accepted a symlink under a bundled root")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want it to contain %q", err, tc.want)
			}
			if _, err := os.Stat(out); err == nil {
				t.Fatal("BuildZip wrote an archive despite refusing a symlink")
			}
		})
	}
}

func TestBuildZipFailsOnUnreadableSubtree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits are not enforced on Windows")
	}
	src := newBuildSource(t)
	locked := filepath.Join(src, "templates", "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "hidden.tmpl"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Skipf("chmod not permitted: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("directory permissions are not enforced for this user")
	}
	out := filepath.Join(t.TempDir(), DefaultBundleFilename)
	if _, err := BuildZip(src, out); err == nil {
		t.Fatal("BuildZip silently skipped an unreadable subtree")
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("BuildZip wrote an archive despite an unreadable subtree")
	}
}

func TestBuildZipBoundsPerFileReads(t *testing.T) {
	src := newBuildSource(t)
	big := filepath.Join(src, "templates", "big.bin")
	if err := os.WriteFile(big, make([]byte, DefaultMaxBundleFileBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), DefaultBundleFilename)
	if _, err := BuildZip(src, out); !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("err = %v, want ErrEntryTooLarge", err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("BuildZip wrote an archive despite an oversized file")
	}

	if err := os.WriteFile(big, make([]byte, DefaultMaxBundleFileBytes), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := BuildZip(src, out); err != nil || res.FileCount != 5 {
		t.Fatalf("file at the limit: %+v err=%v, want 5 files and no error", res, err)
	}
}

func TestValidateCompletenessRetainsLowLevelContract(t *testing.T) {
	zipPath := writeTestZip(t, func(zw *zip.Writer) {
		for _, name := range []string{
			"templates/foundation/AGENTS.md.tmpl",
			"templates/harness-config.yaml.tmpl",
			"templates/packs/capability-pack-registry.yaml",
			"templates/backlog/registries/backlogit.registry.yaml",
			"schemas/harness-config.schema.json",
			"schemas/harness-manifest.schema.json",
			".github/agents/fixture.md",
			".github/skills/fixture/SKILL.md",
			".github/instructions/fixture.md",
			".github/prompts/fixture.md",
			".github/policies/fixture.md",
			"scripts/fixture.ps1",
			"AGENTS.md",
			"README.md",
		} {
			addZipFile(t, zw, name, []byte("fixture\n"))
		}
	})
	b, err := Open(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	if err := ValidateCompleteness(b); err != nil {
		t.Fatalf("low-level bundle completeness rejected legacy fixture: %v", err)
	}
	if err := ValidateInstallCompleteness(b); err == nil ||
		!strings.Contains(err.Error(), "templates/scripts/.env.local.tmpl") {
		t.Fatalf("install completeness error=%v, want missing mandatory install input", err)
	}
}

func TestVersionedBundleResolutionAndCompatibilityPolicy(t *testing.T) {
	if got := VersionedBundleFilename("1.6.0"); got != "gsd-assets-v1.6.0.zip" {
		t.Fatalf("227.001-T:TestVersionedBundleResolutionAndCompatibilityPolicy: VersionedBundleFilename(1.6.0) = %q, want gsd-assets-v1.6.0.zip", got)
	}
	if ver, ok := ParseVersionedBundleFilename("gsd-assets-v1.7.0-rc.1.zip"); !ok || ver != "1.7.0-rc.1" {
		t.Fatalf("ParseVersionedBundleFilename failed: ver=%q ok=%v", ver, ok)
	}
	if CompareSemver("1.6.0", "1.7.0") >= 0 || CompareSemver("1.7.0-rc.1", "1.7.0") >= 0 || CompareSemver("1.7.0", "1.7.0") != 0 {
		t.Fatal("CompareSemver ordering failed")
	}

	root := repoRoot(t)
	gsdDir := t.TempDir()
	v160Path := filepath.Join(gsdDir, "gsd-assets-v1.6.0.zip")
	if _, err := BuildZip(root, v160Path); err != nil {
		t.Fatalf("BuildZip v1.6.0 failed: %v", err)
	}
	b160, err := Open(v160Path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b160.Close() }()
	if err := ValidateCompleteness(b160); err != nil {
		t.Fatalf("ValidateCompleteness on full repo bundle failed: %v", err)
	}

	// Incomplete bundle fails ValidateCompleteness.
	incompleteZip := writeTestZip(t, func(zw *zip.Writer) {
		addZipFile(t, zw, "README.md", []byte("hi"))
	})
	bInc, err := Open(incompleteZip)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bInc.Close() }()
	if err := ValidateCompleteness(bInc); err == nil {
		t.Fatal("expected ValidateCompleteness to fail on incomplete bundle")
	}

	// Exact version pairing without runtime-manifest.json succeeds when matching archive exists,
	// and fails closed with ErrBundleVersionMismatch when only a mismatched versioned archive exists.
	gotPath, err := ResolveArchiveForVersion(gsdDir, "1.6.0")
	if err != nil || gotPath != v160Path {
		t.Fatalf("ResolveArchiveForVersion(1.6.0) = %q, %v; want %q", gotPath, err, v160Path)
	}
	if _, err := ResolveArchiveForVersion(gsdDir, "9.9.9"); !errors.Is(err, ErrBundleVersionMismatch) {
		t.Fatalf("expected ErrBundleVersionMismatch for missing 9.9.9 when v1.6.0 is present, got %v", err)
	}

	// Corrupt runtime-manifest.json fails closed with ErrRuntimeManifestInvalid.
	manifestPath := filepath.Join(gsdDir, RuntimeManifestFilename)
	if err := os.WriteFile(manifestPath, []byte(`{"schema_version":"9.9.9"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(gsdDir, "1.6.0"); !errors.Is(err, ErrRuntimeManifestInvalid) {
		t.Fatalf("expected ErrRuntimeManifestInvalid on bad schema_version, got %v", err)
	}

	// Valid runtime-manifest.json pointing to v1.6.0 resolves v1.6.0; side-by-side v1.7.0 resolves when wantVersion=1.7.0.
	v170Path := filepath.Join(gsdDir, "gsd-assets-v1.7.0.zip")
	if err := os.WriteFile(v170Path, []byte("PK\x05\x06"+strings.Repeat("\x00", 18)), 0o600); err != nil {
		t.Fatal(err)
	}
	v160Raw, err := os.ReadFile(v160Path)
	if err != nil {
		t.Fatal(err)
	}
	exeName := "gsd"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	exeRaw := writeRuntimeExecutableFixture(t, filepath.Join(gsdDir, exeName), runtime.GOOS, true)
	validManifest := `{"schema_version":"1.0.0","active_version":"1.6.0","release_tag":"v1.6.0","executable_path":"` + exeName + `","executable_sha256":"` + fixtureSHA256(exeRaw) + `","bundle_path":"gsd-assets-v1.6.0.zip","bundle_sha256":"` + fixtureSHA256(v160Raw) + `"}`
	if err := os.WriteFile(manifestPath, []byte(validManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := ResolveArchiveForVersion(gsdDir, "1.6.0"); err != nil || p != v160Path {
		t.Fatalf("expected v1.6.0 path from manifest, got %q (%v)", p, err)
	}
	if p, err := ResolveArchiveForVersion(gsdDir, "1.7.0"); err != nil || p != v170Path {
		t.Fatalf("expected side-by-side v1.7.0 path, got %q (%v)", p, err)
	}

	// Manifest with mismatched active_version and versioned bundle_path fails closed with ErrRuntimeManifestInvalid.
	mismatchedManifest := `{"schema_version":"1.0.0","active_version":"1.6.0","release_tag":"v1.6.0","executable_path":"` + exeName + `","executable_sha256":"` + fixtureSHA256(exeRaw) + `","bundle_path":"gsd-assets-v1.7.0.zip","bundle_sha256":"` + fixtureSHA256(v160Raw) + `"}`
	if err := os.WriteFile(manifestPath, []byte(mismatchedManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(gsdDir, "1.6.0"); !errors.Is(err, ErrRuntimeManifestInvalid) {
		t.Fatalf("expected ErrRuntimeManifestInvalid when bundle_path version disagrees with active_version, got %v", err)
	}
	if err := os.WriteFile(manifestPath, []byte(validManifest), 0o600); err != nil {
		t.Fatal(err)
	}

	// Uncommitted activation-intent.json targeting 1.8.0 fails closed with ErrActivationRecoveryRequired.
	intentPath := filepath.Join(gsdDir, ActivationIntentFilename)
	if err := os.WriteFile(intentPath, []byte(`{"schema_version":"1.0.0","target_version":"1.8.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(gsdDir, "1.6.0"); !errors.Is(err, ErrActivationRecoveryRequired) {
		t.Fatalf("expected ErrActivationRecoveryRequired when uncommitted intent exists, got %v", err)
	}
}

func TestBundleRejectsSymlinkAndReparseZipLeaf(t *testing.T) {
	const marker = "237.004-T:TestBundleRejectsSymlinkAndReparseZipLeaf"

	realZip := writeTestZip(t, func(zw *zip.Writer) {
		addZipFile(t, zw, "README.md", []byte("hello"))
	})
	dir := t.TempDir()
	linkZip := filepath.Join(dir, DefaultBundleFilename)
	if err := os.Symlink(realZip, linkZip); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if IsZipPath(linkZip) {
		t.Fatalf("%s: IsZipPath(%q) = true, want false for symlinked zip", marker, linkZip)
	}
	if _, err := Open(linkZip); err == nil {
		t.Fatalf("%s: Open(%q) succeeded for symlinked zip, want error", marker, linkZip)
	}
	if _, err := ResolveArchiveForVersion(dir, ""); err == nil {
		t.Fatalf("%s: ResolveArchiveForVersion(%q, \"\") succeeded with symlinked %s, want error", marker, dir, DefaultBundleFilename)
	}
	if _, err := Open(dir); err == nil {
		t.Fatalf("%s: Open(%q) succeeded with symlinked %s inside dir, want error", marker, dir, DefaultBundleFilename)
	}

	// Also verify versioned zip symlink inside dir is rejected rather than skipped.
	verDir := t.TempDir()
	verLink := filepath.Join(verDir, "gsd-assets-v1.9.0.zip")
	if err := os.Symlink(realZip, verLink); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := ListVersionedArchivesInDir(verDir); err == nil {
		t.Fatalf("%s: ListVersionedArchivesInDir(%q) succeeded on symlinked versioned zip, want error", marker, verDir)
	}
	if _, err := ResolveArchiveForVersion(verDir, ""); err == nil {
		t.Fatalf("%s: ResolveArchiveForVersion(%q, \"\") succeeded on symlinked versioned zip, want error", marker, verDir)
	}
	if _, err := Open(verDir); err == nil {
		t.Fatalf("%s: Open(%q) succeeded on symlinked versioned zip, want error", marker, verDir)
	}
}

func TestResolveArchiveVerifiesManifestRuntimePairAndRejectsUnboundAlias(t *testing.T) {
	const ver = "1.6.0"
	dir := t.TempDir()
	archivePath := filepath.Join(dir, VersionedBundleFilename(ver))
	archiveRaw := []byte("PK\x05\x06" + strings.Repeat("\x00", 18))
	if err := os.WriteFile(archivePath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	exeName := "gsd"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	exePath := filepath.Join(dir, exeName)
	exeRaw := writeRuntimeExecutableFixture(t, exePath, runtime.GOOS, true)
	rm := RuntimeManifest{
		SchemaVersion:    RuntimeManifestSchemaVersion,
		ActiveVersion:    ver,
		ReleaseTag:       "v" + ver,
		ExecutablePath:   exeName,
		ExecutableSHA256: fixtureSHA256(exeRaw),
		BundlePath:       filepath.Base(archivePath),
		BundleSHA256:     fixtureSHA256(archiveRaw),
	}
	writeManifest := func() {
		t.Helper()
		raw, err := json.Marshal(rm)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, RuntimeManifestFilename), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeManifest()

	got, err := ResolveArchiveForVersion(dir, ver)
	if err != nil || got != archivePath {
		t.Fatalf("valid runtime pair resolved as %q (%v), want %q", got, err, archivePath)
	}

	if err := os.WriteFile(archivePath, append(append([]byte(nil), archiveRaw...), 0), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(dir, ver); !errors.Is(err, ErrRuntimeManifestInvalid) {
		t.Fatalf("tampered manifest archive error=%v, want ErrRuntimeManifestInvalid", err)
	}
	if err := os.WriteFile(archivePath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	invalidExe := append([]byte(nil), exeRaw...)
	for i := range invalidExe[:4] {
		invalidExe[i] = 0
	}
	if err := os.WriteFile(exePath, invalidExe, 0o755); err != nil {
		t.Fatal(err)
	}
	rm.ExecutableSHA256 = fixtureSHA256(invalidExe)
	writeManifest()
	if _, err := ResolveArchiveForVersion(dir, ver); !errors.Is(err, ErrRuntimeManifestInvalid) {
		t.Fatalf("invalid executable header error=%v, want ErrRuntimeManifestInvalid", err)
	}

	aliasDir := t.TempDir()
	aliasPath := filepath.Join(aliasDir, DefaultBundleFilename)
	if err := os.WriteFile(aliasPath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveArchiveForVersion(aliasDir, ver); got != "" || !errors.Is(err, ErrBundleVersionMismatch) {
		t.Fatalf("unbound exact-version alias resolved as %q (%v), want ErrBundleVersionMismatch", got, err)
	}
	if _, err := ValidateDirectArchiveForVersion(aliasPath, ver); !errors.Is(err, ErrBundleVersionMismatch) {
		t.Fatalf("direct unbound exact-version alias error=%v, want ErrBundleVersionMismatch", err)
	}

	legacyRoot := t.TempDir()
	legacyBin := filepath.Join(legacyRoot, ".bin")
	legacyGSD := filepath.Join(legacyRoot, ".gsd")
	if err := os.MkdirAll(legacyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(legacyGSD, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyAliasPath := filepath.Join(legacyBin, DefaultBundleFilename)
	if err := os.WriteFile(legacyAliasPath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	runningPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runningRaw, err := os.ReadFile(runningPath)
	if err != nil {
		t.Fatal(err)
	}
	legacyExePath := filepath.Join(legacyBin, exeName)
	if err := os.WriteFile(legacyExePath, runningRaw, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyRM := RuntimeManifest{
		SchemaVersion:    RuntimeManifestSchemaVersion,
		ActiveVersion:    ver,
		ReleaseTag:       "v" + ver,
		ExecutablePath:   exeName,
		ExecutableSHA256: fixtureSHA256(runningRaw),
		BundlePath:       filepath.Base(legacyAliasPath),
		BundleSHA256:     fixtureSHA256(archiveRaw),
	}
	legacyRaw, err := json.Marshal(legacyRM)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyGSD, RuntimeManifestFilename), legacyRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveArchiveForVersion(legacyBin, ver); err != nil || got != legacyAliasPath {
		t.Fatalf("legacy self-runtime alias resolved as %q (%v), want %q", got, err, legacyAliasPath)
	}
	if got, err := ResolveWorkspaceArchiveForVersion(legacyRoot, ver); err != nil || got != legacyAliasPath {
		t.Fatalf("workspace legacy self-runtime alias resolved as %q (%v), want %q", got, err, legacyAliasPath)
	}
	if got, err := ValidateDirectArchiveForVersion(legacyAliasPath, ver); err != nil || got != legacyAliasPath {
		t.Fatalf("direct legacy self-runtime alias resolved as %q (%v), want %q", got, err, legacyAliasPath)
	}
	tamperedAlias := append(append([]byte(nil), archiveRaw...), 0)
	if err := os.WriteFile(legacyAliasPath, tamperedAlias, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(legacyBin, ver); !errors.Is(err, ErrBundleAliasUnbound) {
		t.Fatalf("tampered legacy alias error=%v, want ErrBundleAliasUnbound", err)
	}
	if err := os.WriteFile(legacyAliasPath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyExePath, append(append([]byte(nil), runningRaw...), 0), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(legacyBin, ver); !errors.Is(err, ErrBundleAliasUnbound) {
		t.Fatalf("tampered legacy executable error=%v, want ErrBundleAliasUnbound", err)
	}

	boundAliasDir := t.TempDir()
	boundAliasPath := filepath.Join(boundAliasDir, DefaultBundleFilename)
	if err := os.WriteFile(boundAliasPath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	boundExePath := filepath.Join(boundAliasDir, exeName)
	if err := os.WriteFile(boundExePath, exeRaw, 0o755); err != nil {
		t.Fatal(err)
	}
	boundRM := RuntimeManifest{
		SchemaVersion:    RuntimeManifestSchemaVersion,
		ActiveVersion:    ver,
		ReleaseTag:       "v" + ver,
		ExecutablePath:   exeName,
		ExecutableSHA256: fixtureSHA256(exeRaw),
		BundlePath:       filepath.Base(boundAliasPath),
		BundleSHA256:     fixtureSHA256(archiveRaw),
	}
	boundRaw, err := json.Marshal(boundRM)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(boundAliasDir, RuntimeManifestFilename), boundRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveArchiveForVersion(boundAliasDir, ver); err != nil || got != boundAliasPath {
		t.Fatalf("manifest-bound alias resolved as %q (%v), want %q", got, err, boundAliasPath)
	}
	if got, err := ValidateDirectArchiveForVersion(boundAliasPath, ver); err != nil || got != boundAliasPath {
		t.Fatalf("direct manifest-bound alias resolved as %q (%v), want %q", got, err, boundAliasPath)
	}

	customPath := filepath.Join(t.TempDir(), "renamed-assets.zip")
	if err := os.WriteFile(customPath, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	customRM := rm
	customRM.BundlePath = "other.zip"
	customRaw, err := json.Marshal(customRM)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(customPath), RuntimeManifestFilename), customRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateDirectArchiveForVersion(customPath, ver); !errors.Is(err, ErrBundleVersionMismatch) {
		t.Fatalf("custom unversioned archive escaped manifest binding: %v", err)
	}
}

func TestResolveWorkspaceArchiveVersionMismatchStopsBeforeLegacyDirectory(t *testing.T) {
	const ver = "1.6.0"
	root := t.TempDir()
	binDir, gsdDir := filepath.Join(root, ".bin"), filepath.Join(root, ".gsd")
	for _, dir := range []string{binDir, gsdDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	archiveRaw := []byte("PK\x05\x06" + strings.Repeat("\x00", 18))
	want := filepath.Join(gsdDir, VersionedBundleFilename(ver))
	if err := os.WriteFile(want, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveWorkspaceArchiveForVersion(root, ver); err != nil || got != want {
		t.Fatalf("without a .bin bundle: got %q, err=%v; want %q", got, err, want)
	}
	wrong := filepath.Join(binDir, VersionedBundleFilename("1.5.0"))
	if err := os.WriteFile(wrong, archiveRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveWorkspaceArchiveForVersion(root, ver); got != "" || !errors.Is(err, ErrBundleVersionMismatch) {
		t.Fatalf("with a mismatching .bin bundle: got %q, err=%v; want ErrBundleVersionMismatch", got, err)
	}
}

func TestResolveWorkspaceArchiveContinuesPastForeignLegacyAlias(t *testing.T) {
	const ver = "1.6.0"
	root := t.TempDir()
	binDir := filepath.Join(root, ".bin")
	gsdDir := filepath.Join(root, ".gsd")
	for _, dir := range []string{binDir, gsdDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	archiveRaw := []byte("PK\x05\x06" + strings.Repeat("\x00", 18))
	aliasPath := filepath.Join(binDir, DefaultBundleFilename)
	activePath := filepath.Join(gsdDir, VersionedBundleFilename(ver))
	for _, p := range []string{aliasPath, activePath} {
		if err := os.WriteFile(p, archiveRaw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exeName := "gsd"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	foreignExe := writeRuntimeExecutableFixture(t, filepath.Join(binDir, exeName), runtime.GOOS, true)
	gsdExe := filepath.Join(gsdDir, exeName)
	if err := os.WriteFile(gsdExe, foreignExe, 0o755); err != nil {
		t.Fatal(err)
	}
	foreignExe = append([]byte(nil), foreignExe...)
	foreignExe[0] ^= 0xff
	manifest := RuntimeManifest{
		SchemaVersion:    RuntimeManifestSchemaVersion,
		ActiveVersion:    ver,
		ReleaseTag:       "v" + ver,
		ExecutablePath:   exeName,
		ExecutableSHA256: fixtureSHA256(foreignExe),
		BundlePath:       filepath.Base(aliasPath),
		BundleSHA256:     fixtureSHA256(archiveRaw),
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gsdDir, RuntimeManifestFilename), manifestRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	// .bin has a valid archive/executable pair but not the running executable identity.
	if err := os.WriteFile(filepath.Join(binDir, exeName), foreignExe, 0o755); err != nil {
		t.Fatal(err)
	}
	// .gsd is independently bound to the same bytes and is the valid fallback.
	manifest.BundlePath = filepath.Base(activePath)
	manifestRaw, _ = json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(gsdDir, RuntimeManifestFilename), manifestRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveArchiveForVersion(binDir, ver); !errors.Is(err, ErrBundleAliasUnbound) {
		t.Fatalf("foreign .bin alias error=%v, want ErrBundleAliasUnbound", err)
	}
	foreignGSDExe := append([]byte(nil), foreignExe...)
	foreignGSDExe[0] ^= 0xff
	if err := os.WriteFile(gsdExe, foreignGSDExe, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest.ExecutableSHA256 = fixtureSHA256(foreignGSDExe)
	manifestRaw, _ = json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(gsdDir, RuntimeManifestFilename), manifestRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveWorkspaceArchiveForVersion(root, ver); err != nil || got != activePath {
		t.Fatalf("workspace fallback=%q err=%v, want %q", got, err, activePath)
	}
	if err := os.Remove(activePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(gsdDir, RuntimeManifestFilename)); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveWorkspaceArchiveForVersion(root, ver); !errors.Is(err, ErrBundleAliasUnbound) {
		t.Fatalf("foreign alias without a viable fallback error=%v, want ErrBundleAliasUnbound", err)
	}
}
