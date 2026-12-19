package safefs

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
)

const managedWriteStageStdout = "1"

type managedWritePin struct {
	workspaceRoot   string
	relativePath    string
	relativeParents []string
	leafName        string
	destinationPath string
	parentRoot      *os.Root
	parentHandle    *os.File
	workspace       *os.Root
	rootHandle      *os.File
	ancestorRoots   []*os.Root
	ancestorHandles []*os.File
	ancestorStats   []os.FileInfo
	parent          *os.Root
	parentHandlePin *os.File
	parentStat      os.FileInfo
	leafStat        os.FileInfo
}

var (
	managedWriteVerifyRootHandle = func(*os.File, string, os.FileInfo, os.FileInfo) (*os.File, error) {
		return nil, nil
	}
	managedWriteVerifyPOSIXTrust = func(*managedWritePin) error { return nil }
	managedWriteCommitPOSIX      = func(*managedWritePin, string, os.FileInfo, string, func() error) error {
		return errors.New("managed write: POSIX committer unavailable")
	}
	managedWriteRenameWindows = func(*managedWritePin, string, os.FileInfo, func() error) error {
		return errors.New("managed write: Windows committer unavailable")
	}
	// The expected FileInfo is the committed rollback inode, not a path lookup.
	managedWriteSetTimes = func(*managedWritePin, os.FileInfo, time.Time) error {
		return errors.New("managed write: pinned timestamp restore unavailable")
	}
	managedWriteSyncParent = func(*managedWritePin) error {
		return errors.New("managed write: pinned parent sync unavailable")
	}
	managedWriteTransientRenameError = isTransientRenameError
	managedWriteRootOpenHook         func(string)
	managedWriteCommitHook           func(string)
	managedWritePreRenameHook        func(string, string)
)

// PythonWriteManagedTextScript returns the Python managed-text producer used
// by the R12 write adapters.
func PythonWriteManagedTextScript() string {
	return `import os
import stat
import sys
import uuid

raw = sys.stdin.buffer.read()
rel_path = os.environ.get("GSD_MANAGED_WRITE_REL_PATH", "")
dst_path = os.environ.get("GSD_MANAGED_WRITE_DST_PATH", "")
lower_slash = rel_path.replace("\\", "/").lower()
clean = lower_slash[2:] if lower_slash.startswith("./") else lower_slash
slash_prefixed = "/" + clean
rel_name = rel_path.replace("\\", "/").rsplit("/", 1)[-1]
ext = "." + rel_name.rsplit(".", 1)[-1].lower() if "." in rel_name else ""

unmanaged_segments = (
    "/.backlogit/archive/", "/.backlog/archive/", "/docs/archive/",
    "/archive/checkpoints/", "/archive/checkpoint-amendments/", "/archive/checkpoint-repairs/",
    "/.gsd/checkpoints/amendments/",
    "/.backlogit/checkpoints/", "/.backlog/checkpoints/",
    "/.backlogit/reconcile/", "/.backlog/reconcile/",
    "/internal/ops/testdata/checkpoints/", "/testdata/checkpoints/",
)
unmanaged = ext in (".patch", ".raw", ".golden") or any(s in slash_prefixed for s in unmanaged_segments)
if not unmanaged and not os.path.isabs(rel_path) and ":" not in rel_path:
    if clean == ".gsd/gsd" or clean.startswith(".gsd/gsd.") or clean.startswith(".gsd/gsd/"):
        unmanaged = True
    else:
        unmanaged = any(clean.startswith(prefix) for prefix in (
            ".git/", ".engram/", ".kbdb/", ".bin/", "vendor/", "node_modules/",
            "dist/", "build/", "checkpoints/",
        ))

binary_exts = {
    ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".tar",
    ".exe", ".dll", ".so", ".dylib", ".a", ".o", ".wasm", ".woff", ".woff2", ".ttf",
    ".eot", ".bin", ".dat", ".db", ".sqlite", ".sqlite3", ".pack", ".idx",
}
binary = False
if not unmanaged:
    binary = ext in binary_exts or b"\x00" in raw

out = raw
if not unmanaged and not binary:
    probe = raw[3:] if raw.startswith(b"\xef\xbb\xbf") else raw
    try:
        text = probe.decode("utf-8", "strict")
    except UnicodeDecodeError:
        binary = True
    if not binary and probe:
        text = text.replace("\r\n", "\n").replace("\r", "\n").rstrip("\n")
        if ext in (".bat", ".cmd"):
            out = (text.replace("\n", "\r\n") + "\r\n").encode("utf-8")
        else:
            out = (text + "\n").encode("utf-8")
    elif not binary:
        out = b""

if os.environ.get("GSD_MANAGED_WRITE_STAGE_STDOUT") == "1":
    sys.stdout.buffer.write(out)
    sys.stdout.buffer.flush()
    raise SystemExit(0)

if os.name != "posix" or not hasattr(os, "O_NOFOLLOW") or not hasattr(os, "O_DIRECTORY"):
    raise OSError("unsupported_unpinned_write")
if not dst_path:
    raise OSError("missing GSD_MANAGED_WRITE_DST_PATH")

absolute = os.path.abspath(dst_path)
parent, leaf = os.path.split(absolute)
components = [part for part in parent.split(os.sep) if part]
dir_fd = os.open(os.sep, os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
try:
    for component in components:
        next_fd = os.open(
            component,
            os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC,
            dir_fd=dir_fd,
        )
        os.close(dir_fd)
        dir_fd = next_fd
    try:
        leaf_info = os.stat(leaf, dir_fd=dir_fd, follow_symlinks=False)
    except FileNotFoundError:
        leaf_info = None
    if leaf_info is not None and (stat.S_ISLNK(leaf_info.st_mode) or not stat.S_ISREG(leaf_info.st_mode)):
        raise OSError("ErrPathEscape: refusing non-regular destination")
    temp = "." + leaf + ".tmp." + uuid.uuid4().hex
    fd = os.open(
        temp,
        os.O_RDWR | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW | os.O_CLOEXEC,
        0o600,
        dir_fd=dir_fd,
    )
    moved = False
    try:
        view = memoryview(out)
        while view:
            written = os.write(fd, view)
            view = view[written:]
        os.fsync(fd)
        os.close(fd)
        fd = -1
        os.replace(temp, leaf, src_dir_fd=dir_fd, dst_dir_fd=dir_fd)
        moved = True
        os.fsync(dir_fd)
    finally:
        if fd >= 0:
            os.close(fd)
        if not moved:
            try:
                os.unlink(temp, dir_fd=dir_fd)
            except FileNotFoundError:
                pass
finally:
    os.close(dir_fd)
`
}

// WriteManagedTextViaPython streams data through the Python managed-text
// producer and commits the normalized result.
func WriteManagedTextViaPython(ctx context.Context, pythonBin, dstPath, relPath string, data []byte) error {
	absDst, err := validateManagedDestination(dstPath)
	if err != nil {
		return err
	}
	return writeManagedTextWithRuntime(ctx, "python", pythonBin, filepath.Dir(absDst), filepath.Base(absDst), relPath, data)
}

// WriteManagedTextInRootViaPython writes a workspace-relative path through the
// Python managed-text producer while keeping the workspace commit handle-bound.
func WriteManagedTextInRootViaPython(ctx context.Context, pythonBin, workspaceRoot, relPath string, data []byte) error {
	return writeManagedTextWithRuntime(ctx, "python", pythonBin, workspaceRoot, relPath, relPath, data)
}

// NodeWriteManagedTextScript returns the Node.js managed-text producer used by
// the R12 write adapters.
func NodeWriteManagedTextScript() string {
	return `const fs = require('node:fs');
const path = require('node:path');
const raw = fs.readFileSync(0);
const relPath = process.env.GSD_MANAGED_WRITE_REL_PATH || '';
const lowerSlash = relPath.replaceAll('\\', '/').toLowerCase();
const clean = lowerSlash.startsWith('./') ? lowerSlash.slice(2) : lowerSlash;
const slashPrefixed = '/' + clean;
const slashPath = lowerSlash.replaceAll('\\', '/');
const relName = slashPath.includes('/') ? slashPath.slice(slashPath.lastIndexOf('/') + 1) : slashPath;
const dot = relName.lastIndexOf('.');
const ext = dot >= 0 ? relName.slice(dot) : '';
const unmanagedSegments = [
  '/.backlogit/archive/', '/.backlog/archive/', '/docs/archive/',
  '/archive/checkpoints/', '/archive/checkpoint-amendments/', '/archive/checkpoint-repairs/',
  '/.gsd/checkpoints/amendments/',
  '/.backlogit/checkpoints/', '/.backlog/checkpoints/',
  '/.backlogit/reconcile/', '/.backlog/reconcile/',
  '/internal/ops/testdata/checkpoints/', '/testdata/checkpoints/'
];
let unmanaged = ext === '.patch' || ext === '.raw' || ext === '.golden';
if (!unmanaged) unmanaged = unmanagedSegments.some(seg => slashPrefixed.includes(seg));
if (!unmanaged && !path.isAbsolute(relPath) && !relPath.includes(':')) {
  if (clean === '.gsd/gsd' || clean.startsWith('.gsd/gsd.') || clean.startsWith('.gsd/gsd/')) {
    unmanaged = true;
  } else {
    unmanaged = ['.git/', '.engram/', '.kbdb/', '.bin/', 'vendor/', 'node_modules/', 'dist/', 'build/', 'checkpoints/']
      .some(prefix => clean.startsWith(prefix));
  }
}
const binaryExts = new Set([
  '.png', '.jpg', '.jpeg', '.gif', '.webp', '.ico', '.pdf', '.zip', '.gz', '.tar',
  '.exe', '.dll', '.so', '.dylib', '.a', '.o', '.wasm', '.woff', '.woff2', '.ttf',
  '.eot', '.bin', '.dat', '.db', '.sqlite', '.sqlite3', '.pack', '.idx'
]);
let binary = !unmanaged && (binaryExts.has(ext) || raw.includes(0));
let out = raw;
if (!unmanaged && !binary) {
  const probe = raw.length >= 3 && raw[0] === 0xef && raw[1] === 0xbb && raw[2] === 0xbf
    ? raw.subarray(3)
    : raw;
  try {
    if (probe.length === 0) {
      out = Buffer.alloc(0);
    } else {
      let text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(probe);
      text = text.replaceAll('\r\n', '\n').replaceAll('\r', '\n').replace(/\n+$/, '');
      if (ext === '.bat' || ext === '.cmd') {
        text = text.replaceAll('\n', '\r\n') + '\r\n';
      } else {
        text += '\n';
      }
      out = Buffer.from(text, 'utf8');
    }
  } catch (error) {
    binary = true;
    out = raw;
  }
}
if (process.env.GSD_MANAGED_WRITE_STAGE_STDOUT !== '1') {
  throw new Error('unsupported_unpinned_write');
}
process.stdout.write(out);
`
}

// WriteManagedTextViaNode streams data through the Node.js managed-text
// producer and commits the normalized result.
func WriteManagedTextViaNode(ctx context.Context, nodeBin, dstPath, relPath string, data []byte) error {
	absDst, err := validateManagedDestination(dstPath)
	if err != nil {
		return err
	}
	return writeManagedTextWithRuntime(ctx, "node", nodeBin, filepath.Dir(absDst), filepath.Base(absDst), relPath, data)
}

// WriteManagedTextInRootViaNode writes a workspace-relative path through the
// Node.js managed-text producer while keeping the workspace commit handle-bound.
func WriteManagedTextInRootViaNode(ctx context.Context, nodeBin, workspaceRoot, relPath string, data []byte) error {
	return writeManagedTextWithRuntime(ctx, "node", nodeBin, workspaceRoot, relPath, relPath, data)
}

func validateManagedDestination(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("destination path is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve destination path: %w", err)
	}
	return abs, nil
}

func writeManagedTextWithRuntime(ctx context.Context, runtimeName, runtimeBin, workspaceRoot, relPath, classifyPath string, data []byte) error {
	resolvedBin, err := resolveManagedRuntime(runtimeName, runtimeBin)
	if err != nil {
		return err
	}
	pin, err := openManagedWritePin(workspaceRoot, relPath)
	if err != nil {
		return err
	}
	defer pin.close()

	var stdout, stderr bytes.Buffer
	var args []string
	var script string
	switch runtimeName {
	case "python":
		args = []string{"-I", "-B", "-c", PythonWriteManagedTextScript()}
		script = "python"
	case "node":
		args = []string{"-e", NodeWriteManagedTextScript()}
		script = "node"
	default:
		return fmt.Errorf("unsupported managed-write runtime %q", runtimeName)
	}
	cmd := exec.CommandContext(ctx, resolvedBin, args...)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = managedWriteEnvironment(os.Environ(), pin.workspaceRoot, pin.destinationPath, classifyPath)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s managed write failed: %w: %s", script, err, strings.TrimSpace(stderr.String()))
	}
	return commitManagedTextOutput(pin, stdout.Bytes())
}

func resolveManagedRuntime(runtimeName, requested string) (string, error) {
	if strings.TrimSpace(requested) == "" {
		return "", fmt.Errorf("%s binary path is required", runtimeName)
	}
	resolved, err := exec.LookPath(requested)
	if err == nil && !isWindowsStorePythonAlias(resolved) {
		return resolved, nil
	}
	if runtimeName == "python" && runtime.GOOS == "windows" && filepath.Base(requested) == requested {
		for _, alternate := range []string{"python.exe", "python"} {
			if candidate, lookErr := exec.LookPath(alternate); lookErr == nil && !isWindowsStorePythonAlias(candidate) {
				return candidate, nil
			}
		}
	}
	if err != nil {
		return "", fmt.Errorf("resolve %s binary %q: %w", runtimeName, requested, err)
	}
	return "", fmt.Errorf("%w: refusing Windows Store Python alias %q", ErrPathEscape, resolved)
}

func isWindowsStorePythonAlias(path string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	lower := strings.ToLower(filepath.Clean(path))
	return strings.Contains(lower, `\microsoft\windowsapps\`) &&
		strings.HasPrefix(strings.ToLower(filepath.Base(path)), "python")
}

func managedWriteEnvironment(in []string, workspaceRoot, dstPath, relPath string) []string {
	env := make([]string, 0, len(in)+4)
	for _, entry := range in {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(key)
		blocked := strings.HasPrefix(upper, "GSD_MANAGED_WRITE_") ||
			strings.HasPrefix(upper, "PYTHON") ||
			upper == "NODE_OPTIONS" || upper == "NODE_PATH" ||
			upper == "NODE_EXTRA_CA_CERTS" || upper == "NODE_REDIRECT_WARNINGS"
		if blocked {
			continue
		}
		if upper == "TEMP" || upper == "TMP" || upper == "TMPDIR" || upper == "GIT_CEILING_DIRECTORIES" {
			if !managedWriteEnvValueContained(workspaceRoot, value) {
				continue
			}
		}
		env = append(env, entry)
	}
	return append(env,
		"GSD_MANAGED_WRITE_STAGE_STDOUT="+managedWriteStageStdout,
		"GSD_MANAGED_WRITE_DST_PATH="+dstPath,
		"GSD_MANAGED_WRITE_REL_PATH="+relPath,
	)
}

func managedWriteEnvValueContained(workspaceRoot, value string) bool {
	for _, candidate := range filepath.SplitList(value) {
		if strings.TrimSpace(candidate) == "" || !filepath.IsAbs(candidate) {
			return false
		}
		if _, err := ResolveContainedPath(workspaceRoot, candidate); err != nil {
			return false
		}
	}
	return true
}

func openManagedWritePin(workspaceRoot, relPath string) (*managedWritePin, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return nil, errors.New("workspace root is required")
	}
	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace root: %w", err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve workspace root: %v", ErrPathEscape, err)
	}
	resolvedRoot, err = filepath.Abs(resolvedRoot)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve workspace root: %v", ErrPathEscape, err)
	}
	preRoot, err := os.Lstat(resolvedRoot)
	if err != nil || !preRoot.IsDir() || preRoot.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		backlogroot.IsSymlinkOrReparsePoint(resolvedRoot) {
		return nil, fmt.Errorf("%w: workspace root is not a regular directory", ErrPathEscape)
	}
	if managedWriteRootOpenHook != nil {
		managedWriteRootOpenHook(resolvedRoot)
	}
	if relPath == "" || filepath.IsAbs(relPath) {
		return nil, fmt.Errorf("%w: invalid workspace-relative path %q", ErrPathEscape, relPath)
	}
	parts, err := managedRelativeSegments(relPath)
	if err != nil {
		return nil, err
	}
	resolvedDestination, err := ResolveContainedPath(resolvedRoot, relPath)
	if err != nil {
		return nil, err
	}
	relResolved, err := filepath.Rel(resolvedRoot, resolvedDestination)
	if err != nil || filepath.IsAbs(relResolved) || relResolved == ".." || strings.HasPrefix(relResolved, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%w: destination escapes workspace root", ErrPathEscape)
	}

	parentDir := filepath.Dir(resolvedRoot)
	base := filepath.Base(resolvedRoot)
	if filepath.Clean(parentDir) == filepath.Clean(resolvedRoot) {
		base = "."
	}
	p := &managedWritePin{
		workspaceRoot:   resolvedRoot,
		relativePath:    relPath,
		relativeParents: parts[:len(parts)-1],
		leafName:        parts[len(parts)-1],
		destinationPath: resolvedDestination,
	}
	ok := false
	defer func() {
		if !ok {
			p.close()
		}
	}()
	p.parentRoot, err = os.OpenRoot(parentDir)
	if err != nil {
		return nil, fmt.Errorf("%w: open workspace parent root: %v", ErrPathEscape, err)
	}
	p.parentHandle, err = p.parentRoot.Open(".")
	if err != nil {
		return nil, fmt.Errorf("%w: open workspace parent handle: %v", ErrPathEscape, err)
	}
	anchorStat, err := p.parentRoot.Lstat(base)
	if err != nil || !os.SameFile(preRoot, anchorStat) || !anchorStat.IsDir() ||
		anchorStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, fmt.Errorf("%w: workspace root changed while opening", ErrPathEscape)
	}
	p.workspace, err = p.parentRoot.OpenRoot(base)
	if err != nil {
		return nil, fmt.Errorf("%w: open workspace root: %v", ErrPathEscape, err)
	}
	dotStat, err := p.workspace.Stat(".")
	if err != nil || !dotStat.IsDir() || !os.SameFile(preRoot, dotStat) || !os.SameFile(anchorStat, dotStat) {
		return nil, fmt.Errorf("%w: workspace root identity mismatch", ErrPathEscape)
	}
	p.rootHandle, err = managedWriteVerifyRootHandle(p.parentHandle, base, preRoot, dotStat)
	if err != nil {
		return nil, err
	}
	if err := p.verifyWorkspaceAnchor(preRoot); err != nil {
		return nil, err
	}
	if err := p.walkAncestors(); err != nil {
		return nil, err
	}
	p.leafStat, err = p.inspectLeaf()
	if err != nil {
		return nil, err
	}
	if err := managedWriteVerifyPOSIXTrust(p); err != nil {
		return nil, err
	}
	ok = true
	return p, nil
}

func managedRelativeSegments(relPath string) ([]string, error) {
	if strings.ContainsRune(relPath, 0) {
		return nil, fmt.Errorf("%w: invalid NUL in relative path", ErrPathEscape)
	}
	parts := strings.FieldsFunc(relPath, func(r rune) bool { return r == '/' || r == '\\' })
	normalized := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return nil, fmt.Errorf("%w: parent traversal in %q", ErrPathEscape, relPath)
		}
		normalized = append(normalized, part)
	}
	if len(normalized) == 0 {
		return nil, fmt.Errorf("%w: empty workspace-relative path", ErrPathEscape)
	}
	return normalized, nil
}

func (p *managedWritePin) walkAncestors() error {
	cur := p.workspace
	currentAbs := p.workspaceRoot
	for _, seg := range p.relativeParents {
		pre, err := cur.Lstat(seg)
		if err != nil {
			return fmt.Errorf("%w: lstat ancestor %s: %v", ErrPathEscape, seg, err)
		}
		currentAbs = filepath.Join(currentAbs, seg)
		if pre.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !pre.IsDir() ||
			backlogroot.IsSymlinkOrReparsePoint(currentAbs) {
			return fmt.Errorf("%w: ancestor %s is a symlink, reparse point, or non-directory", ErrPathEscape, seg)
		}
		next, err := cur.OpenRoot(seg)
		if err != nil {
			return fmt.Errorf("%w: open ancestor %s: %v", ErrPathEscape, seg, err)
		}
		p.ancestorRoots = append(p.ancestorRoots, next)
		handle, err := next.Open(".")
		if err != nil {
			return fmt.Errorf("%w: open ancestor handle %s: %v", ErrPathEscape, seg, err)
		}
		p.ancestorHandles = append(p.ancestorHandles, handle)
		dot, err := next.Stat(".")
		post, postErr := cur.Lstat(seg)
		if err != nil || postErr != nil || !dot.IsDir() || !post.IsDir() ||
			!os.SameFile(pre, dot) || !os.SameFile(dot, post) {
			return fmt.Errorf("%w: ancestor %s identity changed while opening", ErrPathEscape, seg)
		}
		p.ancestorStats = append(p.ancestorStats, dot)
		cur = next
	}
	p.parent = cur
	parentHandle, err := cur.Open(".")
	if err != nil {
		return fmt.Errorf("%w: open pinned destination parent handle: %v", ErrPathEscape, err)
	}
	p.parentHandlePin = parentHandle
	parentStat, err := cur.Stat(".")
	if err != nil || !parentStat.IsDir() {
		return fmt.Errorf("%w: stat pinned destination parent: %v", ErrPathEscape, err)
	}
	p.parentStat = parentStat
	return nil
}

func (p *managedWritePin) inspectLeaf() (os.FileInfo, error) {
	info, err := p.parent.Lstat(p.leafName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: lstat destination: %v", ErrPathEscape, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		backlogroot.IsSymlinkOrReparsePoint(p.destinationPath) {
		return nil, fmt.Errorf("%w: destination is a symlink, reparse point, directory, FIFO, socket, or device", ErrPathEscape)
	}
	return info, nil
}

func (p *managedWritePin) verifyWorkspaceAnchor(expected os.FileInfo) error {
	base := filepath.Base(p.workspaceRoot)
	if filepath.Clean(filepath.Dir(p.workspaceRoot)) == filepath.Clean(p.workspaceRoot) {
		base = "."
	}
	anchor, err := p.parentRoot.Lstat(base)
	dot, dotErr := p.workspace.Stat(".")
	live, liveErr := os.Lstat(p.workspaceRoot)
	if err != nil || dotErr != nil || liveErr != nil ||
		!anchor.IsDir() || !dot.IsDir() || !live.IsDir() ||
		!os.SameFile(expected, anchor) || !os.SameFile(expected, dot) || !os.SameFile(expected, live) ||
		backlogroot.IsSymlinkOrReparsePoint(p.workspaceRoot) {
		return fmt.Errorf("%w: workspace root detached or changed", ErrPathEscape)
	}
	return nil
}

func (p *managedWritePin) verifyAncestors() error {
	rootStat, err := p.workspace.Stat(".")
	liveRoot, liveErr := os.Lstat(p.workspaceRoot)
	if err != nil || liveErr != nil || !os.SameFile(rootStat, liveRoot) {
		return fmt.Errorf("%w: workspace root detached before commit", ErrPathEscape)
	}
	cur := p.workspace
	for idx, seg := range p.relativeParents {
		st, err := cur.Lstat(seg)
		if err != nil || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !st.IsDir() ||
			!os.SameFile(p.ancestorStats[idx], st) {
			return fmt.Errorf("%w: ancestor %s detached or changed before commit", ErrPathEscape, seg)
		}
		next, err := cur.OpenRoot(seg)
		if err != nil {
			return fmt.Errorf("%w: open ancestor %s before commit: %v", ErrPathEscape, seg, err)
		}
		dot, statErr := next.Stat(".")
		if statErr != nil || !os.SameFile(p.ancestorStats[idx], dot) {
			_ = next.Close()
			return fmt.Errorf("%w: ancestor %s identity mismatch before commit", ErrPathEscape, seg)
		}
		if cur != p.workspace {
			_ = cur.Close()
		}
		cur = next
	}
	if cur != p.workspace {
		_ = cur.Close()
	}
	return nil
}

func (p *managedWritePin) close() {
	if p == nil {
		return
	}
	for idx := len(p.ancestorHandles) - 1; idx >= 0; idx-- {
		_ = p.ancestorHandles[idx].Close()
	}
	if p.parentHandlePin != nil {
		_ = p.parentHandlePin.Close()
	}
	for idx := len(p.ancestorRoots) - 1; idx >= 0; idx-- {
		_ = p.ancestorRoots[idx].Close()
	}
	if p.rootHandle != nil {
		_ = p.rootHandle.Close()
	}
	if p.workspace != nil {
		_ = p.workspace.Close()
	}
	if p.parentHandle != nil {
		_ = p.parentHandle.Close()
	}
	if p.parentRoot != nil {
		_ = p.parentRoot.Close()
	}
}

func commitManagedTextOutput(p *managedWritePin, normalized []byte) (err error) {
	return commitManagedTextOutputAs(p, normalized, p.leafStat, CASFilePerm(p.leafMode()), nil)
}

func (p *managedWritePin) leafMode() fs.FileMode {
	if p == nil || p.leafStat == nil {
		return 0o600
	}
	return p.leafStat.Mode()
}

func commitManagedTextOutputAs(p *managedWritePin, normalized []byte, expectedLeaf os.FileInfo, perm fs.FileMode, beforeRename func() error) (err error) {
	if p == nil || p.parent == nil {
		return fmt.Errorf("%w: managed-write destination is not pinned", ErrPathEscape)
	}
	if err := p.verifyAncestors(); err != nil {
		return err
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("managed write nonce: %w", err)
	}
	tmpLeaf := "." + p.leafName + ".tmp." + hex.EncodeToString(nonce)
	tmp, err := p.parent.OpenFile(tmpLeaf, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%w: create managed-write temporary: %v", ErrPathEscape, err)
	}
	tmpClosed := false
	tmpMoved := false
	defer func() {
		if !tmpClosed {
			_ = tmp.Close()
		}
		if !tmpMoved {
			if removeErr := removeManagedTemp(p.parent, tmpLeaf); removeErr != nil {
				err = errors.Join(err, removeErr)
			}
		}
	}()
	if _, err = tmp.Write(normalized); err != nil {
		return fmt.Errorf("managed write temporary: %w", err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("managed write temporary chmod: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("managed write fsync: %w", err)
	}
	tmpStat, statErr := tmp.Stat()
	closeErr := tmp.Close()
	tmpClosed = true
	if statErr != nil {
		return fmt.Errorf("managed write temporary stat: %w", statErr)
	}
	if closeErr != nil {
		return fmt.Errorf("managed write temporary close: %w", closeErr)
	}
	staged, err := p.parent.Lstat(tmpLeaf)
	if err != nil || !staged.Mode().IsRegular() || !os.SameFile(tmpStat, staged) {
		return fmt.Errorf("%w: managed-write temporary identity mismatch", ErrPathEscape)
	}
	if err := p.verifyAncestors(); err != nil {
		return err
	}
	release, err := acquireManagedWriteCommitLock(p)
	if err != nil {
		return err
	}
	defer release()
	if managedWriteCommitHook != nil {
		managedWriteCommitHook(p.destinationPath)
	}
	if err := p.verifyAncestors(); err != nil {
		return err
	}
	currentLeaf, err := p.inspectLeaf()
	if err != nil {
		return err
	}
	if expectedLeaf == nil && currentLeaf != nil || expectedLeaf != nil && (currentLeaf == nil || !os.SameFile(expectedLeaf, currentLeaf)) {
		return fmt.Errorf("%w: destination changed before commit", ErrPathEscape)
	}
	stagedAgain, err := p.parent.Lstat(tmpLeaf)
	if err != nil || !stagedAgain.Mode().IsRegular() || !os.SameFile(tmpStat, stagedAgain) {
		return fmt.Errorf("%w: managed-write temporary changed under commit lock", ErrPathEscape)
	}
	var backupLeaf string
	if expectedLeaf != nil {
		backupLeaf = "." + p.leafName + ".bak." + hex.EncodeToString(nonce)
	}
	originalLeafStat := p.leafStat
	p.leafStat = expectedLeaf
	defer func() { p.leafStat = originalLeafStat }()
	if runtime.GOOS != "windows" {
		err = managedWriteCommitPOSIX(p, tmpLeaf, tmpStat, backupLeaf, beforeRename)
	} else {
		err = commitManagedTextAdapterWindows(p, tmpLeaf, tmpStat, expectedLeaf, beforeRename)
	}
	if err == nil {
		if syncErr := managedWriteSyncParent(p); syncErr != nil {
			err = fmt.Errorf("managed write: sync destination parent: %w: %w", errors.Join(ErrAtomicWriteCommitted, ErrAtomicWriteParentSync), syncErr)
		} else if syncErr := syncParentDir(filepath.Dir(p.destinationPath)); syncErr != nil {
			err = fmt.Errorf("managed write: sync destination parent: %w: %w", errors.Join(ErrAtomicWriteCommitted, ErrAtomicWriteParentSync), syncErr)
		} else if verifyErr := p.verifyAncestors(); verifyErr != nil {
			err = fmt.Errorf("managed write: committed ancestor verification: %w: %w", ErrAtomicWriteCommitted, verifyErr)
		}
	}
	if err == nil {
		tmpMoved = true
	}
	return err
}

func commitManagedTextAdapterWindows(p *managedWritePin, tmpLeaf string, tmpStat, expectedLeaf os.FileInfo, beforeRename func() error) error {
	const maxAttempts = 6
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := p.verifyAncestors(); err != nil {
			return err
		}
		current, err := p.inspectLeaf()
		if err != nil {
			return err
		}
		if expectedLeaf == nil && current != nil || expectedLeaf != nil && (current == nil || !os.SameFile(expectedLeaf, current)) {
			return fmt.Errorf("%w: destination changed before Windows commit", ErrPathEscape)
		}
		renameErr := managedWriteRenameWindows(p, tmpLeaf, tmpStat, beforeRename)
		if renameErr == nil {
			committed, err := p.parent.Lstat(p.leafName)
			if err != nil || committed == nil || !committed.Mode().IsRegular() || !os.SameFile(tmpStat, committed) {
				return fmt.Errorf("%w: committed destination identity mismatch: %w", ErrPathEscape, errors.Join(ErrAtomicWriteCommitted, err))
			}
			if err := p.verifyAncestors(); err != nil {
				return fmt.Errorf("committed ancestor verification: %w: %w", ErrAtomicWriteCommitted, err)
			}
			return nil
		}
		if attempt+1 < maxAttempts && managedWriteTransientRenameError(renameErr) && current != nil && current.Mode().IsRegular() && current.Mode().Perm()&0o200 != 0 {
			time.Sleep(time.Duration(1<<attempt) * 5 * time.Millisecond)
			continue
		}
		return fmt.Errorf("managed write: Windows rename: %w", renameErr)
	}
	return fmt.Errorf("managed write: Windows rename exhausted retries")
}

func syncManagedWriteParent(p *managedWritePin) error {
	if p == nil || p.parentHandlePin == nil {
		return fmt.Errorf("%w: managed-write destination parent is not pinned", ErrPathEscape)
	}
	return managedWriteSyncParent(p)
}

func acquireManagedWriteCommitLock(p *managedWritePin) (func(), error) {
	if p == nil || p.parent == nil {
		return nil, fmt.Errorf("%w: managed-write destination is not pinned", ErrPathEscape)
	}
	lockLeaf := "." + p.leafName + ".managed-write.lock"
	for attempt := 0; attempt < 8; attempt++ {
		release, err := AcquireRootedFileLock(p.parent, lockLeaf)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, ErrRecordingActive) {
			return nil, err
		}
		time.Sleep(time.Duration(1<<min(attempt, 6)) * 5 * time.Millisecond)
	}
	return nil, fmt.Errorf("managed write: commit lock contention: %w", ErrRecordingActive)
}

func removeManagedTemp(root *os.Root, leaf string) error {
	info, err := root.Lstat(leaf)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("managed write: stat temporary for cleanup: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%w: refusing to remove unsafe temporary %s", ErrPathEscape, leaf)
	}
	if err := root.Remove(leaf); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("managed write: remove temporary: %w", err)
	}
	return nil
}
