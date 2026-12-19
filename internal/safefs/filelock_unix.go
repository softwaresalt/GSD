//go:build !windows

package safefs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/softwaresalt/GSD/internal/backlogroot"
)

const lockOpenAttempts = 8

// AcquireRootedFileLock acquires a lock and removes its file on release.
func AcquireRootedFileLock(dirRoot *os.Root, lockLeaf string) (func(), error) {
	return acquireOSLockFileInRootMode(dirRoot, lockLeaf, true)
}

// AcquirePersistentRootedFileLock acquires a lock without unlinking on release.
func AcquirePersistentRootedFileLock(dirRoot *os.Root, lockLeaf string) (func(), error) {
	return acquireOSLockFileInRootMode(dirRoot, lockLeaf, false)
}

func acquireOSLockFileInRootMode(
	dirRoot *os.Root,
	lockLeaf string,
	removeOnRelease bool,
) (func(), error) {
	if dirRoot == nil {
		return nil, fmt.Errorf("%w: nil review lock root", ErrPathEscape)
	}
	if err := validateReviewLockLeaf(lockLeaf); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < lockOpenAttempts; attempt++ {
		preStat, err := dirRoot.Lstat(lockLeaf)
		switch {
		case err == nil && (preStat.Mode()&os.ModeSymlink != 0 || !preStat.Mode().IsRegular() || multiplyLinked(preStat)):
			return nil, fmt.Errorf("%w: review lock leaf is not a single-linked regular file", ErrPathEscape)
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("record review: stat rooted lock file: %w", err)
		}

		f, err := dirRoot.OpenFile(lockLeaf, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK) {
				return nil, fmt.Errorf("%w: review lock file is a symlink", ErrPathEscape)
			}
			return nil, fmt.Errorf("record review: open rooted lock file: %w", err)
		}
		fdStat, statErr := f.Stat()
		if statErr != nil {
			_ = f.Close()
			return nil, fmt.Errorf("record review: stat rooted lock file: %w", statErr)
		}
		if !fdStat.Mode().IsRegular() || multiplyLinked(fdStat) {
			_ = f.Close()
			return nil, fmt.Errorf("%w: review lock leaf is not a single-linked regular file", ErrPathEscape)
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrRecordingActive
			}
			return nil, fmt.Errorf("record review: lock rooted file: %w", err)
		}
		pathStat, pathErr := dirRoot.Lstat(lockLeaf)
		if errors.Is(pathErr, fs.ErrNotExist) || (pathErr == nil && !os.SameFile(fdStat, pathStat)) {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			continue
		}
		if pathErr != nil || !pathStat.Mode().IsRegular() || multiplyLinked(pathStat) {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			if pathErr != nil {
				return nil, fmt.Errorf("record review: stat rooted lock file: %w", pathErr)
			}
			return nil, fmt.Errorf("%w: rooted review lock changed identity", ErrPathEscape)
		}

		var releaseOnce sync.Once
		release := func() {
			releaseOnce.Do(func() {
				if removeOnRelease {
					cur, lerr := dirRoot.Lstat(lockLeaf)
					if lerr == nil && os.SameFile(fdStat, cur) && !multiplyLinked(cur) {
						_ = dirRoot.Remove(lockLeaf)
					}
				}
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			})
		}
		if err := stampLockOwner(f, release); err != nil {
			return nil, err
		}
		return release, nil
	}
	return nil, fmt.Errorf("record review: rooted lock file kept changing identity: %w", ErrRecordingActive)
}

func linkLeafInPinnedDir(dirRoot *os.Root, parentDir string, dotStat os.FileInfo, tmpLeaf, lockLeaf string, tmpStat os.FileInfo) error {
	if dirRoot == nil || dotStat == nil || tmpStat == nil {
		return fmt.Errorf("%w: nil pinned-directory argument", ErrPathEscape)
	}
	if err := validateReviewLockLeaf(tmpLeaf); err != nil {
		return err
	}
	if err := validateReviewLockLeaf(lockLeaf); err != nil {
		return err
	}
	tmpCheck, err := dirRoot.Lstat(tmpLeaf)
	if err != nil || !tmpCheck.Mode().IsRegular() || tmpCheck.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(tmpStat, tmpCheck) {
		if pathErr := verifyUnixPinnedDirPath(parentDir, dotStat); pathErr != nil {
			return errors.Join(pathErr, normalizeRemoveError(dirRoot.Remove(tmpLeaf)))
		}
		return fmt.Errorf("%w: temporary lock leaf changed identity", ErrPathEscape)
	}

	dirFile, err := os.OpenFile(parentDir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		cleanupErr := dirRoot.Remove(tmpLeaf)
		return errors.Join(fmt.Errorf("%w: open pinned review directory: %v", ErrPathEscape, err), normalizeRemoveError(cleanupErr))
	}
	defer func() { _ = dirFile.Close() }()
	dirFileStat, err := dirFile.Stat()
	if err != nil || !dirFileStat.IsDir() || !os.SameFile(dotStat, dirFileStat) {
		cleanupErr := dirRoot.Remove(tmpLeaf)
		return errors.Join(fmt.Errorf("%w: pinned review directory identity changed", ErrPathEscape), normalizeRemoveError(cleanupErr))
	}
	if err := verifyUnixPinnedDirPath(parentDir, dotStat); err != nil {
		return errors.Join(err, normalizeRemoveError(dirRoot.Remove(tmpLeaf)))
	}
	if testHookBeforeLink != nil {
		testHookBeforeLink(parentDir)
	}

	linkErr := unix.Linkat(int(dirFile.Fd()), tmpLeaf, int(dirFile.Fd()), lockLeaf, 0)
	runtime.KeepAlive(dirFile)
	if testHookAfterLink != nil {
		testHookAfterLink(parentDir)
	}
	pathErr := verifyUnixPinnedDirPath(parentDir, dotStat)
	if linkErr != nil {
		if pathErr != nil {
			return errors.Join(pathErr, normalizeRemoveError(dirRoot.Remove(tmpLeaf)))
		}
		switch {
		case errors.Is(linkErr, unix.EEXIST), errors.Is(linkErr, fs.ErrExist):
			return fs.ErrExist
		case errors.Is(linkErr, unix.ENOENT), errors.Is(linkErr, unix.ELOOP), errors.Is(linkErr, fs.ErrNotExist):
			return fmt.Errorf("%w: publish rooted lock leaf: %v", ErrPathEscape, linkErr)
		default:
			return fmt.Errorf("publish rooted lock leaf: %w", linkErr)
		}
	}

	linkedStat, linkedErr := dirRoot.Lstat(lockLeaf)
	if pathErr != nil || linkedErr != nil || !linkedStat.Mode().IsRegular() || linkedStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(tmpStat, linkedStat) {
		rollbackErr := rollbackPublishedReviewLock(dirRoot, tmpStat, tmpLeaf, lockLeaf)
		return errors.Join(fmt.Errorf("%w: published rooted lock changed identity", ErrPathEscape), pathErr, linkedErr, rollbackErr)
	}
	return nil
}

func isSingleOrTwinLink(f *os.File, maxLinks uint32) (uint32, error) {
	if f == nil {
		return 0, fmt.Errorf("%w: nil review lock file", ErrPathEscape)
	}
	info, err := f.Stat()
	if err != nil {
		return 0, fmt.Errorf("%w: stat review lock file: %v", ErrPathEscape, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || uint64(st.Nlink) > uint64(maxLinks) {
		return 0, fmt.Errorf("%w: review lock file is not regular or link count is unsafe", ErrPathEscape)
	}
	return uint32(st.Nlink), nil
}

var (
	testHookBeforeLink func(parentDir string)
	testHookAfterLink  func(parentDir string)
)

// AcquireFileLock takes a non-blocking exclusive flock on lockAbs. The leaf is
// opened with O_NOFOLLOW so a planted symlink is never followed, and the held
// inode is re-verified against the path because a previous holder unlinks the
// file (while still holding the lock) on release.
func AcquireFileLock(lockAbs string) (func(), error) {
	for attempt := 0; attempt < lockOpenAttempts; attempt++ {
		if err := rejectUnsafeLockLeaf(lockAbs); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(lockAbs, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK) {
				return nil, fmt.Errorf("%w: review lock file is a symlink", ErrPathEscape)
			}
			return nil, fmt.Errorf("record review: open lock file: %w", err)
		}
		fdStat, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("record review: stat lock file: %w", err)
		}
		if !fdStat.Mode().IsRegular() {
			_ = f.Close()
			return nil, fmt.Errorf("%w: review lock file is not a regular file", ErrPathEscape)
		}
		if multiplyLinked(fdStat) {
			_ = f.Close()
			return nil, errLockLeafMultiplyLinked
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrRecordingActive
			}
			return nil, fmt.Errorf("record review: lock file: %w", err)
		}
		pathStat, err := os.Lstat(lockAbs)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !os.SameFile(fdStat, pathStat)) {
			// A prior holder unlinked this inode before we locked it; retry on the current one.
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			continue
		}
		if err != nil || pathStat.Mode()&os.ModeSymlink != 0 || !pathStat.Mode().IsRegular() {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			if err != nil {
				return nil, fmt.Errorf("record review: stat lock file: %w", err)
			}
			return nil, fmt.Errorf("%w: review lock file is not a regular file", ErrPathEscape)
		}
		if multiplyLinked(fdStat) || multiplyLinked(pathStat) {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			return nil, errLockLeafMultiplyLinked
		}

		var releaseOnce sync.Once
		release := func() {
			releaseOnce.Do(func() {
				// Never unlink a leaf that gained another link while it was held.
				if cur, lerr := os.Lstat(lockAbs); lerr == nil && os.SameFile(fdStat, cur) && !multiplyLinked(cur) {
					_ = os.Remove(lockAbs)
				}
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			})
		}
		if err := stampLockOwner(f, release); err != nil {
			return nil, err
		}

		return release, nil
	}
	return nil, fmt.Errorf("record review: lock file kept changing identity: %w", ErrRecordingActive)
}

func validateReviewLockLeaf(leaf string) error {
	if leaf == "" || leaf == "." || leaf == ".." || strings.ContainsAny(leaf, `/\`) {
		return fmt.Errorf("%w: invalid review lock leaf %q", ErrPathEscape, leaf)
	}
	return nil
}

func verifyUnixPinnedDirPath(parentDir string, dotStat os.FileInfo) error {
	pathStat, err := os.Lstat(parentDir)
	if err != nil || !pathStat.IsDir() || pathStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		backlogroot.IsSymlinkOrReparsePoint(parentDir) || !os.SameFile(dotStat, pathStat) {
		return fmt.Errorf("%w: pinned review directory changed identity", ErrPathEscape)
	}
	return nil
}

func normalizeRemoveError(err error) error {
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("rollback review lock leaf: %w", err)
}

func rollbackPublishedReviewLock(dirRoot *os.Root, tmpStat os.FileInfo, tmpLeaf, lockLeaf string) error {
	var rollbackErrs []error
	cur, err := dirRoot.Lstat(lockLeaf)
	switch {
	case err == nil:
		if os.SameFile(tmpStat, cur) {
			rollbackErrs = append(rollbackErrs, normalizeRemoveError(dirRoot.Remove(lockLeaf)))
		}
	case !errors.Is(err, fs.ErrNotExist):
		rollbackErrs = append(rollbackErrs, fmt.Errorf("stat published review lock leaf: %w", err))
	}
	rollbackErrs = append(rollbackErrs, normalizeRemoveError(dirRoot.Remove(tmpLeaf)))
	return errors.Join(rollbackErrs...)
}

var errLockLeafMultiplyLinked = fmt.Errorf("%w: review lock file is multiply linked (nlink > 1)", ErrPathEscape)

func multiplyLinked(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}

// ErrReadContainedOversized reports that a workspace-contained file exceeded the caller's size bound.
var ErrReadContainedOversized = errors.New("contained file exceeds maximum allowed size")

// ErrLeafReplaced reports that a regular leaf file was atomically replaced or disappeared during ReadContainedReviewFile.
var ErrLeafReplaced = errors.New("contained leaf identity changed during read")

// InspectRegularSingleLinkFile verifies that f is an open handle to a regular,
// single-link (nlink == 1) file.
func InspectRegularSingleLinkFile(f *os.File) error {
	return inspectRegularSingleLinkFile(f)
}

func openContainedLeafReadOnly(root *os.Root, leaf string) (*os.File, error) {
	return root.OpenFile(leaf, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

// ResolveContainedRelSegments resolves the workspace root and validates the
// candidate's workspace-relative components without opening its leaf.
func ResolveContainedRelSegments(workspaceRoot, candidatePath string) (string, []string, error) {
	if workspaceRoot == "" {
		return "", nil, fmt.Errorf("%w: empty workspace root", ErrPathEscape)
	}
	if strings.ContainsRune(candidatePath, 0) || strings.ContainsRune(workspaceRoot, 0) {
		return "", nil, fmt.Errorf("%w: NUL byte in path", ErrPathEscape)
	}
	if !filepath.IsAbs(candidatePath) && (strings.HasPrefix(candidatePath, "/") || strings.HasPrefix(candidatePath, `\`)) {
		return "", nil, fmt.Errorf("%w: %q", ErrPathEscape, candidatePath)
	}
	absWS, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", nil, fmt.Errorf("containment: root: %v", err)
	}
	resolvedWorkspaceRoot, err := filepath.EvalSymlinks(absWS)
	if err != nil {
		return "", nil, fmt.Errorf("%w: resolve root: %v", ErrPathEscape, err)
	}
	if st, serr := os.Stat(resolvedWorkspaceRoot); serr != nil || !st.IsDir() {
		return "", nil, errors.New("containment: root is not a directory")
	}
	rawRel := candidatePath
	if filepath.IsAbs(candidatePath) {
		vol := filepath.VolumeName(candidatePath)
		if !strings.EqualFold(vol, filepath.VolumeName(absWS)) {
			return "", nil, fmt.Errorf("%w: %q", ErrPathEscape, candidatePath)
		}
		rest := candidatePath[len(vol):]
		rawRel = untrustedSuffix(absWS, resolvedWorkspaceRoot, candidatePath, rest)
		if strings.HasPrefix(rawRel, "/") || strings.HasPrefix(rawRel, `\`) {
			return "", nil, fmt.Errorf("%w: %q", ErrPathEscape, candidatePath)
		}
	}
	if err := RejectUnsafePathNames(rawRel); err != nil {
		return "", nil, fmt.Errorf("%w: %q: %v", ErrPathEscape, candidatePath, err)
	}
	var segments []string
	for _, seg := range strings.FieldsFunc(rawRel, func(r rune) bool { return r == filepath.Separator || r == '/' }) {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", nil, fmt.Errorf("%w: parent traversal %q", ErrPathEscape, candidatePath)
		}
		segments = append(segments, seg)
	}
	if len(segments) == 0 {
		return "", nil, fmt.Errorf("%w: empty relative path %q", ErrPathEscape, candidatePath)
	}
	return resolvedWorkspaceRoot, segments, nil
}

// ReadContainedReviewFile traverses candidatePath segment-by-segment inside
// workspaceRoot using directory-handle-confined os.Root operations and reads
// up to maxBytes from the verified single-link regular file handle.
func ReadContainedReviewFile(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error) {
	resolvedWorkspaceRoot, segments, err := ResolveContainedRelSegments(workspaceRoot, candidatePath)
	if err != nil {
		return nil, nil, err
	}
	rootDir, err := os.OpenRoot(resolvedWorkspaceRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: open workspace root: %v", ErrPathEscape, err)
	}
	defer func() {
		_ = rootDir.Close()
	}()
	curRoot := rootDir
	defer func() {
		if curRoot != nil && curRoot != rootDir {
			_ = curRoot.Close()
		}
	}()
	var ancestorStats []os.FileInfo
	for idx, seg := range segments[:len(segments)-1] {
		preSt, lerr := curRoot.Lstat(seg)
		if lerr != nil {
			if errors.Is(lerr, fs.ErrNotExist) {
				if rerr := verifyAncestorsStillReachable(rootDir, resolvedWorkspaceRoot, segments[:idx], ancestorStats); rerr != nil {
					return nil, nil, rerr
				}
				return nil, nil, lerr
			}
			return nil, nil, fmt.Errorf("%w: lstat %s: %v", ErrPathEscape, seg, lerr)
		}
		if preSt.Mode()&os.ModeSymlink != 0 || preSt.Mode()&os.ModeIrregular != 0 || !preSt.IsDir() {
			return nil, nil, fmt.Errorf("%w: ancestor %s is not a regular directory", ErrPathEscape, seg)
		}
		if testHookAfterAncestorLstat != nil {
			testHookAfterAncestorLstat(seg)
		}
		nextRoot, oerr := curRoot.OpenRoot(seg)
		if oerr != nil {
			return nil, nil, fmt.Errorf("%w: open root %s: %v", ErrPathEscape, seg, oerr)
		}
		if testHookAfterAncestorOpenRoot != nil {
			testHookAfterAncestorOpenRoot(seg)
		}
		dotStat, dotErr := nextRoot.Stat(".")
		postSt, postErr := curRoot.Lstat(seg)
		if dotErr != nil || postErr != nil ||
			!dotStat.IsDir() || !postSt.IsDir() || postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
			!os.SameFile(preSt, dotStat) || !os.SameFile(dotStat, postSt) {
			_ = nextRoot.Close()
			return nil, nil, fmt.Errorf("%w: ancestor directory identity mismatch on %s", ErrPathEscape, seg)
		}
		if curRoot != rootDir {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
		ancestorStats = append(ancestorStats, dotStat)
	}
	leaf := segments[len(segments)-1]
	preLeafSt, err := curRoot.Lstat(leaf)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if rerr := verifyAncestorsStillReachable(rootDir, resolvedWorkspaceRoot, segments[:len(segments)-1], ancestorStats); rerr != nil {
				return nil, nil, rerr
			}
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("%w: lstat %s: %v", ErrPathEscape, leaf, err)
	}
	if preLeafSt.Mode()&os.ModeSymlink != 0 || preLeafSt.Mode()&os.ModeIrregular != 0 || !preLeafSt.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%w: %s is not a regular file", ErrPathEscape, leaf)
	}
	if testHookAfterLeafLstat != nil {
		testHookAfterLeafLstat(leaf)
	}
	f, err := openContainedLeafReadOnly(curRoot, leaf)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: open %s: %v", ErrPathEscape, leaf, err)
	}
	defer func() { _ = f.Close() }()
	if testHookAfterLeafOpen != nil {
		testHookAfterLeafOpen(leaf)
	}
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return nil, nil, err
	}
	fdStat, err := f.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("stat opened %s: %w", leaf, err)
	}
	postLeafSt, err := curRoot.Lstat(leaf)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("%w: %w: leaf %s disappeared during read", ErrPathEscape, ErrLeafReplaced, leaf)
		}
		return nil, nil, fmt.Errorf("%w: post-lstat %s: %v", ErrPathEscape, leaf, err)
	}
	if !postLeafSt.Mode().IsRegular() || postLeafSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, nil, fmt.Errorf("%w: leaf identity mismatch on %s", ErrPathEscape, leaf)
	}
	if !os.SameFile(preLeafSt, fdStat) || !os.SameFile(fdStat, postLeafSt) {
		return nil, nil, fmt.Errorf("%w: %w: leaf identity mismatch on %s", ErrPathEscape, ErrLeafReplaced, leaf)
	}
	if maxBytes <= 0 {
		maxBytes = defaultContainedFileLimit
	}
	if fdStat.Size() > maxBytes {
		return nil, fdStat, fmt.Errorf("%w: file exceeds %d bytes", ErrReadContainedOversized, maxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fdStat, fmt.Errorf("read %s: %w", leaf, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fdStat, fmt.Errorf("%w: file exceeds %d bytes", ErrReadContainedOversized, maxBytes)
	}
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return nil, nil, err
	}
	if err := verifyAncestorsStillReachable(rootDir, resolvedWorkspaceRoot, segments[:len(segments)-1], ancestorStats); err != nil {
		return nil, nil, err
	}
	if err := verifyPathStillReachesDescriptor(rootDir, segments, fdStat); err != nil {
		return nil, nil, err
	}
	return data, fdStat, nil
}

func verifyAncestorsStillReachable(rootDir *os.Root, resolvedWorkspaceRoot string, ancestors []string, expected []os.FileInfo) error {
	rootDot, rerr := rootDir.Stat(".")
	wsSt, werr := os.Lstat(resolvedWorkspaceRoot)
	if rerr != nil || werr != nil || wsSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !wsSt.IsDir() || !os.SameFile(rootDot, wsSt) {
		return fmt.Errorf("%w: workspace root detached or changed during lookup", ErrPathEscape)
	}
	cur := rootDir
	defer func() {
		if cur != nil && cur != rootDir {
			_ = cur.Close()
		}
	}()
	for i, seg := range ancestors {
		st, err := cur.Lstat(seg)
		if err != nil || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !st.IsDir() || !os.SameFile(expected[i], st) {
			return fmt.Errorf("%w: ancestor %s detached or changed during lookup", ErrPathEscape, seg)
		}
		next, err := cur.OpenRoot(seg)
		if err != nil {
			return fmt.Errorf("%w: ancestor %s detached during lookup: %v", ErrPathEscape, seg, err)
		}
		dotSt, dotErr := next.Stat(".")
		if dotErr != nil || !dotSt.IsDir() || !os.SameFile(expected[i], dotSt) {
			_ = next.Close()
			return fmt.Errorf("%w: ancestor %s identity changed during lookup", ErrPathEscape, seg)
		}
		if cur != rootDir {
			_ = cur.Close()
		}
		cur = next
	}
	return nil
}

func verifyPathStillReachesDescriptor(rootDir *os.Root, segments []string, expected os.FileInfo) error {
	cur := rootDir
	defer func() {
		if cur != nil && cur != rootDir {
			_ = cur.Close()
		}
	}()
	for _, seg := range segments[:len(segments)-1] {
		st, err := cur.Lstat(seg)
		if err != nil || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !st.IsDir() {
			return fmt.Errorf("%w: ancestor %s detached or changed during read", ErrPathEscape, seg)
		}
		next, err := cur.OpenRoot(seg)
		if err != nil {
			return fmt.Errorf("%w: ancestor %s detached during read: %v", ErrPathEscape, seg, err)
		}
		dotSt, dotErr := next.Stat(".")
		if dotErr != nil || !dotSt.IsDir() || !os.SameFile(st, dotSt) {
			_ = next.Close()
			return fmt.Errorf("%w: ancestor %s identity changed during read", ErrPathEscape, seg)
		}
		if cur != rootDir {
			_ = cur.Close()
		}
		cur = next
	}
	leaf := segments[len(segments)-1]
	leafSt, err := cur.Lstat(leaf)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %w: leaf %s disappeared during read", ErrPathEscape, ErrLeafReplaced, leaf)
		}
		return fmt.Errorf("%w: leaf %s detached or changed during read", ErrPathEscape, leaf)
	}
	if !leafSt.Mode().IsRegular() || leafSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%w: leaf %s detached or changed during read", ErrPathEscape, leaf)
	}
	if !os.SameFile(expected, leafSt) {
		return fmt.Errorf("%w: %w: leaf %s detached or changed during read", ErrPathEscape, ErrLeafReplaced, leaf)
	}
	return nil
}

var (
	testHookAfterAncestorLstat    func(seg string)
	testHookAfterAncestorOpenRoot func(seg string)
	testHookAfterLeafLstat        func(leaf string)
	testHookAfterLeafOpen         func(leaf string)
)

func inspectRegularSingleLinkFile(f *os.File) error {
	if f == nil {
		return fmt.Errorf("%w: nil file handle", ErrPathEscape)
	}
	fdStat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: stat log handle: %w", err)
	}
	st, ok := fdStat.Sys().(*syscall.Stat_t)
	if !fdStat.Mode().IsRegular() || !ok {
		return fmt.Errorf("%w: opened file is not a regular file", ErrPathEscape)
	}
	if st.Nlink == 0 {
		return fmt.Errorf("%w: %w: opened file was detached concurrently", ErrPathEscape, ErrLeafReplaced)
	}
	if st.Nlink != 1 {
		return fmt.Errorf("%w: opened file is not single-linked", ErrPathEscape)
	}
	return nil
}

// IsProcessAlive reports whether pid refers to a currently running non-zombie OS process.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	if raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		s := string(raw)
		if idx := strings.LastIndexByte(s, ')'); idx >= 0 && idx+2 < len(s) {
			fields := strings.Fields(s[idx+2:])
			if len(fields) > 0 && fields[0] == "Z" {
				return false
			}
		}
	}
	return true
}

// FindDescendantPIDs returns live process IDs whose parent (or ancestor) is parentPID.
func FindDescendantPIDs(parentPID int) []int {
	if parentPID <= 0 {
		return nil
	}
	childrenOf := map[int][]int{}
	if entries, err := os.ReadDir("/proc"); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			pid, perr := strconv.Atoi(e.Name())
			if perr != nil || pid <= 0 {
				continue
			}
			raw, rerr := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
			if rerr != nil {
				continue
			}
			s := string(raw)
			idx := strings.LastIndexByte(s, ')')
			if idx < 0 || idx+2 >= len(s) {
				continue
			}
			fields := strings.Fields(s[idx+2:])
			if len(fields) < 2 || fields[0] == "Z" {
				continue
			}
			if ppid, aerr := strconv.Atoi(fields[1]); aerr == nil && pid != ppid {
				childrenOf[ppid] = append(childrenOf[ppid], pid)
			}
		}
	} else if outBytes, psErr := exec.Command("ps", "-axo", "pid=,ppid=,stat=").Output(); psErr == nil {
		for _, line := range strings.Split(string(outBytes), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			if len(fields) >= 3 && strings.HasPrefix(fields[2], "Z") {
				continue
			}
			pid, err1 := strconv.Atoi(fields[0])
			ppid, err2 := strconv.Atoi(fields[1])
			if err1 == nil && err2 == nil && pid > 0 && pid != ppid {
				childrenOf[ppid] = append(childrenOf[ppid], pid)
			}
		}
	}
	var out []int
	seen := map[int]bool{parentPID: true}
	queue := append([]int(nil), childrenOf[parentPID]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		queue = append(queue, childrenOf[cur]...)
	}
	return out
}
