// Package harnessread implements the portable ordinary-containment reader for harness resolution inputs.
package harnessread

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode"

	"github.com/softwaresalt/GSD/internal/bundle"
)

// TrustRoot identifies the two static trust roots a request may name.
type TrustRoot string

const (
	TrustRootWorkspace TrustRoot = "workspace"
	TrustRootGSD       TrustRoot = "gsd"
	TrustRootGSDHome   TrustRoot = "gsd_home"
)

// ReadErrorCode is the closed set of read failure codes.
type ReadErrorCode string

const (
	ErrLexicalInvalid   ReadErrorCode = "LEXICAL_INVALID"
	ErrOutsideTrustRoot ReadErrorCode = "OUTSIDE_TRUST_ROOT"
	ErrPathNotFound     ReadErrorCode = "PATH_NOT_FOUND"
	ErrNotRegularFile   ReadErrorCode = "NOT_REGULAR_FILE"
	ErrFileSizeLimit    ReadErrorCode = "FILE_SIZE_LIMIT"
	ErrTotalSizeLimit   ReadErrorCode = "TOTAL_SIZE_LIMIT"
	ErrFileCountLimit   ReadErrorCode = "FILE_COUNT_LIMIT"
	ErrIO               ReadErrorCode = "IO"
)

const (
	redactedPath = "<redacted>"
	chunkBytes   = 64 * 1024
)

var (
	separatorsRe  = regexp.MustCompile(`[\\/]`)
	reservedStems = buildReservedStems()
)

func buildReservedStems() map[string]bool {
	stems := map[string]bool{
		"CON":     true,
		"PRN":     true,
		"AUX":     true,
		"NUL":     true,
		"CONIN$":  true,
		"CONOUT$": true,
	}
	suffixes := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "\u00b9", "\u00b2", "\u00b3"}
	for _, dev := range []string{"COM", "LPT"} {
		for _, s := range suffixes {
			stems[dev+s] = true
		}
	}
	return stems
}

// ReadLimits defines per-reader limits. Claims and reservations are never refunded.
type ReadLimits struct {
	MaxFiles      int
	MaxFileBytes  int
	MaxTotalBytes int
}

// DefaultReadLimits returns the FI-2 default reader limits.
func DefaultReadLimits() ReadLimits {
	return ReadLimits{
		MaxFiles:      256,
		MaxFileBytes:  4 * 1024 * 1024,
		MaxTotalBytes: 32 * 1024 * 1024,
	}
}

// ReadUsage is a monotonic usage snapshot of file claims made and bytes reserved.
type ReadUsage struct {
	FilesClaimed  int
	BytesReserved int
}

// ReadResult holds Data on success or Error with a root-relative (or redacted) Path on failure.
type ReadResult struct {
	Data  []byte
	Error ReadErrorCode
	Path  string
}

func failureResult(code ReadErrorCode, p string) ReadResult {
	return ReadResult{Data: nil, Error: code, Path: p}
}

func lexicalComponents(relativePath string) []string {
	if relativePath == "" {
		return nil
	}
	for _, r := range relativePath {
		if unicode.Is(unicode.Cc, r) {
			return nil
		}
	}
	if relativePath[0] == '\\' || relativePath[0] == '/' || strings.ContainsRune(relativePath, ':') {
		return nil
	}
	components := separatorsRe.Split(relativePath, -1)
	for _, comp := range components {
		if comp == "" || comp == "." || comp == ".." || strings.HasSuffix(comp, ".") || strings.HasSuffix(comp, " ") {
			return nil
		}
		stem := comp
		if idx := strings.IndexByte(comp, '.'); idx >= 0 {
			stem = comp[:idx]
		}
		stem = strings.ToUpper(strings.TrimRight(stem, " "))
		if reservedStems[stem] {
			return nil
		}
	}
	return components
}

func resolveRealPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	head := abs
	var tail []string
	for {
		parent := filepath.Dir(head)
		name := filepath.Base(head)
		if name == "" || parent == head {
			return abs, nil
		}
		tail = append(tail, name)
		head = parent
		if resolvedHead, err := filepath.EvalSymlinks(head); err == nil {
			parts := []string{resolvedHead}
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...), nil
		}
	}
}

func exactParts(p string) []string {
	cleaned := filepath.Clean(p)
	vol := filepath.VolumeName(cleaned)
	rest := strings.TrimPrefix(cleaned, vol)
	rest = strings.ReplaceAll(rest, "/", string(filepath.Separator))
	var out []string
	if runtime.GOOS == "windows" {
		out = append(out, strings.ToLower(vol))
	} else {
		out = append(out, vol)
	}
	for _, part := range strings.Split(rest, string(filepath.Separator)) {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// IsContainedFunc is the injectable containment check seam.
var IsContainedFunc = isContainedDefault

func isContainedDefault(root, target string) bool {
	rootParts := exactParts(root)
	targetParts := exactParts(target)
	if len(targetParts) < len(rootParts) {
		return false
	}
	for i := range rootParts {
		if rootParts[i] != targetParts[i] {
			return false
		}
	}
	return true
}

// ReadChunkFunc is the injectable chunk reader seam.
var ReadChunkFunc = func(f *os.File, n int) ([]byte, error) {
	buf := make([]byte, n)
	nr, err := f.Read(buf)
	if err == io.EOF {
		if nr > 0 {
			return buf[:nr], nil
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return buf[:nr], nil
}

// Reader reads bounded bytes from files under the two trust roots of one workspace.
type Reader struct {
	limits        ReadLimits
	roots         map[TrustRoot]string
	homeZip       string
	filesClaimed  int
	bytesReserved int
}

// OpenReader opens a Reader over workspaceRoot and <workspaceRoot>/.gsd.
func OpenReader(workspaceRoot string, limits *ReadLimits) (*Reader, error) {
	lim := DefaultReadLimits()
	if limits != nil {
		if limits.MaxFiles < 0 || limits.MaxFileBytes < 0 || limits.MaxTotalBytes < 0 {
			return nil, errors.New("limits must be >= 0")
		}
		lim = *limits
	}
	wsResolved, err := resolveRealPath(workspaceRoot)
	if err != nil {
		wsResolved = filepath.Clean(workspaceRoot)
	}
	ahPath := filepath.Join(wsResolved, ".gsd")
	ahResolved, err := resolveRealPath(ahPath)
	roots := map[TrustRoot]string{
		TrustRootWorkspace: wsResolved,
	}
	if err == nil && slicesEqual(exactParts(ahResolved), exactParts(ahPath)) {
		roots[TrustRootGSD] = ahResolved
	}
	return &Reader{
		limits: lim,
		roots:  roots,
	}, nil
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SetGSDHome binds the TrustRootGSDHome root to a gsd home directory or gsd-assets.zip path.
func (r *Reader) SetGSDHome(home string) {
	if home == "" {
		return
	}
	if zp := resolveHomeZip(home); zp != "" {
		r.homeZip = zp
		return
	}
	resolved, err := resolveRealPath(home)
	if err != nil {
		resolved = filepath.Clean(home)
	}
	r.homeZip = ""
	r.roots[TrustRootGSDHome] = resolved
}

func resolveHomeZip(home string) string {
	if info, err := os.Stat(home); err == nil && info.Mode().IsRegular() && strings.HasSuffix(strings.ToLower(home), ".zip") {
		return home
	}
	return ""
}

func (r *Reader) readHomeZip(components []string, displayPath string) ReadResult {
	b, err := bundle.Open(r.homeZip)
	if err != nil {
		return failureResult(ErrIO, displayPath)
	}
	defer func() { _ = b.Close() }()
	rc, declared, err := b.OpenFile(strings.Join(components, "/"))
	switch {
	case err == nil:
	case errors.Is(err, os.ErrNotExist):
		return failureResult(ErrPathNotFound, displayPath)
	case errors.Is(err, os.ErrInvalid):
		return failureResult(ErrNotRegularFile, displayPath)
	case errors.Is(err, bundle.ErrEntryTooLarge):
		return failureResult(ErrFileSizeLimit, displayPath)
	default:
		return failureResult(ErrIO, displayPath)
	}
	defer func() { _ = rc.Close() }()
	limits := r.limits
	remaining := limits.MaxTotalBytes - r.bytesReserved
	if declared > int64(limits.MaxFileBytes) {
		return failureResult(ErrFileSizeLimit, displayPath)
	}
	if declared > int64(remaining) {
		return failureResult(ErrTotalSizeLimit, displayPath)
	}
	r.bytesReserved += int(declared)
	bound := limits.MaxFileBytes
	if remaining < bound {
		bound = remaining
	}
	limit := int64(math.MaxInt64)
	if int64(bound) < math.MaxInt64 {
		limit = int64(bound) + 1
	}
	data, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return failureResult(ErrIO, displayPath)
	}
	if extra := len(data) - int(declared); extra > 0 {
		r.bytesReserved += extra
	}
	if len(data) > limits.MaxFileBytes {
		return failureResult(ErrFileSizeLimit, displayPath)
	}
	if len(data) > remaining {
		return failureResult(ErrTotalSizeLimit, displayPath)
	}
	return ReadResult{Data: data, Path: displayPath}
}

// Usage returns a monotonic snapshot of file claims and byte reservations.
func (r *Reader) Usage() ReadUsage {
	return ReadUsage{
		FilesClaimed:  r.filesClaimed,
		BytesReserved: r.bytesReserved,
	}
}

// ReadBytes reads one file under root.
func (r *Reader) ReadBytes(root TrustRoot, relativePath string) ReadResult {
	if root != TrustRootWorkspace && root != TrustRootGSD && root != TrustRootGSDHome {
		return failureResult(ErrLexicalInvalid, redactedPath)
	}
	components := lexicalComponents(relativePath)
	if components == nil {
		return failureResult(ErrLexicalInvalid, redactedPath)
	}
	displayPath := strings.Join(components, "/")
	if r.filesClaimed >= r.limits.MaxFiles {
		return failureResult(ErrFileCountLimit, displayPath)
	}
	r.filesClaimed++
	if root == TrustRootGSDHome && r.homeZip != "" {
		return r.readHomeZip(components, displayPath)
	}
	rootPath, ok := r.roots[root]
	if !ok || rootPath == "" {
		return failureResult(ErrOutsideTrustRoot, displayPath)
	}
	joined := filepath.Join(append([]string{rootPath}, components...)...)
	target, err := resolveRealPath(joined)
	if err != nil {
		return failureResult(ErrIO, displayPath)
	}
	if !IsContainedFunc(rootPath, target) {
		return failureResult(ErrOutsideTrustRoot, displayPath)
	}
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) || isNotDirError(err) {
			return failureResult(ErrPathNotFound, displayPath)
		}
		return failureResult(ErrIO, displayPath)
	}
	if !info.Mode().IsRegular() {
		return failureResult(ErrNotRegularFile, displayPath)
	}
	return r.boundedRead(target, displayPath)
}

func isNotDirError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not a directory") || strings.Contains(msg, "the directory name is invalid")
}

func (r *Reader) boundedRead(target, displayPath string) ReadResult {
	f, err := os.Open(target)
	if err != nil {
		if os.IsNotExist(err) || isNotDirError(err) {
			return failureResult(ErrPathNotFound, displayPath)
		}
		return failureResult(ErrIO, displayPath)
	}
	res := r.readOpenFile(f, displayPath)
	if closeErr := f.Close(); closeErr != nil && res.Error == "" {
		return failureResult(ErrIO, displayPath)
	}
	return res
}

func (r *Reader) readOpenFile(f *os.File, displayPath string) ReadResult {
	info, err := f.Stat()
	if err != nil {
		return failureResult(ErrIO, displayPath)
	}
	if !info.Mode().IsRegular() {
		return failureResult(ErrNotRegularFile, displayPath)
	}
	size := int(info.Size())
	limits := r.limits
	remaining := limits.MaxTotalBytes - r.bytesReserved
	if size > limits.MaxFileBytes {
		return failureResult(ErrFileSizeLimit, displayPath)
	}
	if size > remaining {
		return failureResult(ErrTotalSizeLimit, displayPath)
	}
	r.bytesReserved += size
	charged := size
	bound := limits.MaxFileBytes
	if remaining < bound {
		bound = remaining
	}
	if bound < math.MaxInt {
		bound++
	}
	var chunks []byte
	held := 0
	for {
		toRead := bound - held
		if toRead > chunkBytes {
			toRead = chunkBytes
		}
		chunk, err := ReadChunkFunc(f, toRead)
		if err != nil {
			return failureResult(ErrIO, displayPath)
		}
		if len(chunk) == 0 {
			if chunks == nil {
				chunks = []byte{}
			}
			return ReadResult{Data: chunks, Error: "", Path: displayPath}
		}
		chunks = append(chunks, chunk...)
		held += len(chunk)
		if held > charged {
			r.bytesReserved += held - charged
			charged = held
			if held > limits.MaxFileBytes {
				return failureResult(ErrFileSizeLimit, displayPath)
			}
			if r.bytesReserved > limits.MaxTotalBytes {
				return failureResult(ErrTotalSizeLimit, displayPath)
			}
		}
	}
}
