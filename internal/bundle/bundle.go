// Package bundle provides unified, zero-unpacking read access to GSD assets
// (templates, schemas, agents, skills, instructions, prompts, policies, scripts)
// from either a two-file distribution archive (gsd-assets.zip) or a source directory.
package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultBundleFilename is the canonical filename for the GSD content archive
// placed alongside the gsd executable in the two-file distribution.
const DefaultBundleFilename = "gsd-assets.zip"

// AltBundleFilename is an accepted alias for the GSD content archive.
const AltBundleFilename = "gsd.zip"

// BundledRoots lists the repository subdirectories and files packaged into gsd-assets.zip.
var BundledRoots = []string{
	"templates",
	"schemas",
	".github/agents",
	".github/skills",
	".github/instructions",
	".github/prompts",
	".github/policies",
	"scripts",
	"AGENTS.md",
	"README.md",
}

// Bundle provides read-only access to GSD templates, schemas, and harness assets
// backed either by an in-memory/on-disk .zip archive (without unpacking) or a directory.
type Bundle struct {
	sourcePath string
	isZip      bool
	zipEntries map[string]*zip.File
	closer     io.Closer
}

// DefaultMaxBundleFileBytes is the per-file size limit applied by Bundle.ReadFile.
const DefaultMaxBundleFileBytes int64 = 16 << 20

// ErrEntryTooLarge reports a bundle entry that exceeds the permitted size.
var ErrEntryTooLarge = errors.New("bundle entry exceeds size limit")

// OpenFile opens relPath for streaming and returns the reader with the entry's declared size.
// The caller must close the reader and enforce its own limits against the declared size
// before buffering.
func (b *Bundle) OpenFile(relPath string) (io.ReadCloser, int64, error) {
	norm := normalizeRel(relPath)
	if norm == "" {
		return nil, 0, fmt.Errorf("invalid bundle relative path %q", relPath)
	}
	if b.isZip {
		zf, ok := b.zipEntries[norm]
		if !ok {
			return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrNotExist}
		}
		if !zf.Mode().IsRegular() {
			return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}
		}
		if zf.UncompressedSize64 > math.MaxInt64 {
			return nil, 0, fmt.Errorf("%w: %s (declared size exceeds int64)", ErrEntryTooLarge, norm)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, 0, err
		}
		return rc, int64(zf.UncompressedSize64), nil
	}
	f, err := os.Open(filepath.Join(b.sourcePath, filepath.FromSlash(norm)))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}
	}
	return f, info.Size(), nil
}

// ReadFileBounded reads relPath, failing with ErrEntryTooLarge when the declared or actual
// size exceeds maxBytes. The declared size is checked before any bytes are read or allocated.
func (b *Bundle) ReadFileBounded(relPath string, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 {
		return nil, fmt.Errorf("invalid bundle maxBytes %d", maxBytes)
	}
	rc, declared, err := b.OpenFile(relPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	if declared > maxBytes {
		return nil, fmt.Errorf("%w: %s (%d > %d)", ErrEntryTooLarge, relPath, declared, maxBytes)
	}
	limit := int64(math.MaxInt64)
	if maxBytes < math.MaxInt64 {
		limit = maxBytes + 1
	}
	data, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s (> %d)", ErrEntryTooLarge, relPath, maxBytes)
	}
	return data, nil
}

// IsZipPath reports whether p points to a .zip file on disk.
func IsZipPath(p string) bool {
	if p == "" {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(p), ".zip") {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// ResolveArchiveInDir checks whether dir contains gsd-assets.zip or gsd.zip.
func ResolveArchiveInDir(dir string) string {
	for _, name := range []string{DefaultBundleFilename, AltBundleFilename} {
		cand := filepath.Join(dir, name)
		if IsZipPath(cand) {
			return cand
		}
	}
	return ""
}

// Open opens a Bundle from sourcePath, which may be:
//  1. A path to a .zip archive (e.g. gsd-assets.zip) — read directly without unpacking;
//  2. A directory containing templates/ and schemas/ (source/dev layout);
//  3. A directory containing gsd-assets.zip or gsd.zip (two-file install layout).
func Open(sourcePath string) (*Bundle, error) {
	if sourcePath == "" {
		return nil, fmt.Errorf("empty bundle source path")
	}
	abs, err := filepath.Abs(sourcePath)
	if err != nil {
		abs = filepath.Clean(sourcePath)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if info.Mode().IsRegular() && strings.HasSuffix(strings.ToLower(abs), ".zip") {
		return openZipBundle(abs)
	}
	if info.IsDir() {
		// If the directory has templates/ and schemas/ directly, use directory mode;
		// otherwise if it contains gsd-assets.zip / gsd.zip, open that zip directly.
		tInfo, err1 := os.Stat(filepath.Join(abs, "templates"))
		sInfo, err2 := os.Stat(filepath.Join(abs, "schemas"))
		if err1 == nil && tInfo.IsDir() && err2 == nil && sInfo.IsDir() {
			return &Bundle{sourcePath: abs, isZip: false}, nil
		}
		if zipCand := ResolveArchiveInDir(abs); zipCand != "" {
			return openZipBundle(zipCand)
		}
		return &Bundle{sourcePath: abs, isZip: false}, nil
	}
	return nil, fmt.Errorf("unsupported bundle source: %s", abs)
}

func openZipBundle(zipPath string) (*Bundle, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip bundle %s: %w", zipPath, err)
	}
	entries := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		norm := normalizeRel(f.Name)
		if norm == "" || f.FileInfo().IsDir() {
			continue
		}
		entries[norm] = f
	}
	return &Bundle{
		sourcePath: zipPath,
		isZip:      true,
		zipEntries: entries,
		closer:     zr,
	}, nil
}

// Close closes the underlying zip reader if backed by a zip archive.
func (b *Bundle) Close() error {
	if b != nil && b.closer != nil {
		return b.closer.Close()
	}
	return nil
}

// SourcePath returns the resolved path to the zip file or directory backing this Bundle.
func (b *Bundle) SourcePath() string { return b.sourcePath }

// IsZip returns true when this Bundle reads directly from a .zip file without unpacking.
func (b *Bundle) IsZip() bool { return b.isZip }

func normalizeRel(relPath string) string {
	s := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	if s == "" || s == "." {
		return ""
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return ""
	}
	return cleaned
}

// Exists reports whether relPath exists as a regular file in the bundle.
func (b *Bundle) Exists(relPath string) bool {
	norm := normalizeRel(relPath)
	if norm == "" {
		return false
	}
	if b.isZip {
		_, ok := b.zipEntries[norm]
		return ok
	}
	info, err := os.Stat(filepath.Join(b.sourcePath, filepath.FromSlash(norm)))
	return err == nil && info.Mode().IsRegular()
}

// ReadFile reads the raw bytes of relPath, bounded by DefaultMaxBundleFileBytes.
func (b *Bundle) ReadFile(relPath string) ([]byte, error) {
	return b.ReadFileBounded(relPath, DefaultMaxBundleFileBytes)
}

// List returns all regular file paths (in forward-slash relative form) under prefix, sorted.
func (b *Bundle) List(prefix string) ([]string, error) {
	normPrefix := normalizeRel(prefix)
	if b.isZip {
		var out []string
		for k := range b.zipEntries {
			if normPrefix == "" || k == normPrefix || strings.HasPrefix(k, normPrefix+"/") {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out, nil
	}
	startDir := b.sourcePath
	if normPrefix != "" {
		startDir = filepath.Join(b.sourcePath, filepath.FromSlash(normPrefix))
	}
	info, err := os.Stat(startDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if info.Mode().IsRegular() {
		return []string{normPrefix}, nil
	}
	var out []string
	err = filepath.WalkDir(startDir, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return nil
		}
		rel, rErr := filepath.Rel(b.sourcePath, p)
		if rErr != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// readBundledFile reads one bundled file, refusing anything above
// DefaultMaxBundleFileBytes so BuildZip never produces an archive its own
// Bundle.ReadFile would reject.
func readBundledFile(fullPath, rel string) ([]byte, error) {
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, DefaultMaxBundleFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > DefaultMaxBundleFileBytes {
		return nil, fmt.Errorf("%w: %s (> %d)", ErrEntryTooLarge, rel, DefaultMaxBundleFileBytes)
	}
	return data, nil
}

// lstatBundledRoot returns the Lstat info of rootEntry under srcAbs, or nil when
// it does not exist. Every ancestor directory below srcAbs is Lstat-ed too, so
// a symlinked parent such as .github cannot redirect the bundled root outside
// the source tree. srcAbs itself may legitimately be reached through a link.
func lstatBundledRoot(srcAbs, rootEntry string) (fs.FileInfo, error) {
	comps := strings.Split(rootEntry, "/")
	cur := srcAbs
	var info fs.FileInfo
	for i, comp := range comps {
		cur = filepath.Join(cur, comp)
		var err error
		if info, err = os.Lstat(cur); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, fmt.Errorf("bundle: stat bundled root %s: %w", rootEntry, err)
		}
		if i == len(comps)-1 {
			break
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, fmt.Errorf("bundle: refusing symlink ancestor %s of bundled root %s", strings.Join(comps[:i+1], "/"), rootEntry)
		}
		if !info.IsDir() {
			return nil, nil
		}
	}
	return info, nil
}

// BuildResult summarizes a completed BuildZip operation.
type BuildResult struct {
	OutputPath string `json:"output_path"`
	FileCount  int    `json:"file_count"`
	TotalBytes int64  `json:"total_bytes"`
	SHA256     string `json:"sha256"`
}

// BuildZip packages GSD's templates, schemas, agents, skills, instructions, prompts,
// policies, and scripts from sourceRoot into a deterministic zip archive at outputZipPath.
func BuildZip(sourceRoot, outputZipPath string) (BuildResult, error) {
	srcAbs, err := filepath.Abs(sourceRoot)
	if err != nil {
		return BuildResult{}, err
	}
	outAbs, err := filepath.Abs(outputZipPath)
	if err != nil {
		return BuildResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outAbs), 0o755); err != nil {
		return BuildResult{}, err
	}

	var relFiles []string
	seen := make(map[string]bool)
	for _, rootEntry := range BundledRoots {
		full := filepath.Join(srcAbs, filepath.FromSlash(rootEntry))
		info, sErr := lstatBundledRoot(srcAbs, rootEntry)
		if sErr != nil {
			return BuildResult{}, sErr
		}
		if info == nil {
			continue
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return BuildResult{}, fmt.Errorf("bundle: refusing symlink bundled root %s", rootEntry)
		}
		if info.Mode().IsRegular() {
			rel := normalizeRel(rootEntry)
			if rel != "" && !seen[rel] {
				seen[rel] = true
				relFiles = append(relFiles, rel)
			}
			continue
		}
		if info.IsDir() {
			walkErr := filepath.WalkDir(full, func(p string, d fs.DirEntry, wErr error) error {
				if wErr != nil {
					return wErr
				}
				if d.IsDir() {
					return nil
				}
				rel, rErr := filepath.Rel(srcAbs, p)
				if rErr != nil {
					return rErr
				}
				if !d.Type().IsRegular() {
					return fmt.Errorf("bundle: refusing non-regular file %s (%s)", filepath.ToSlash(rel), d.Type())
				}
				relSlash := normalizeRel(filepath.ToSlash(rel))
				if relSlash != "" && !seen[relSlash] {
					seen[relSlash] = true
					relFiles = append(relFiles, relSlash)
				}
				return nil
			})
			if walkErr != nil {
				return BuildResult{}, walkErr
			}
			continue
		}
		return BuildResult{}, fmt.Errorf("bundle: refusing non-regular bundled root %s (%s)", rootEntry, info.Mode().Type())
	}
	sort.Strings(relFiles)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fixedTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var totalBytes int64

	for _, rel := range relFiles {
		fullPath := filepath.Join(srcAbs, filepath.FromSlash(rel))
		raw, rErr := readBundledFile(fullPath, rel)
		if rErr != nil {
			_ = zw.Close()
			return BuildResult{}, rErr
		}
		hdr := &zip.FileHeader{
			Name:     rel,
			Method:   zip.Deflate,
			Modified: fixedTime,
		}
		w, cErr := zw.CreateHeader(hdr)
		if cErr != nil {
			_ = zw.Close()
			return BuildResult{}, cErr
		}
		if _, wErr := w.Write(raw); wErr != nil {
			_ = zw.Close()
			return BuildResult{}, wErr
		}
		totalBytes += int64(len(raw))
	}
	if err := zw.Close(); err != nil {
		return BuildResult{}, err
	}

	zipBytes := buf.Bytes()
	if err := os.WriteFile(outAbs, zipBytes, 0o644); err != nil {
		return BuildResult{}, err
	}
	sum := sha256.Sum256(zipBytes)
	return BuildResult{
		OutputPath: outAbs,
		FileCount:  len(relFiles),
		TotalBytes: totalBytes,
		SHA256:     hex.EncodeToString(sum[:]),
	}, nil
}
