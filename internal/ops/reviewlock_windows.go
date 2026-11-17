//go:build windows

package ops

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	fileFlagOpenReparsePoint  = 0x00200000
	fileAttributeReparsePoint = 0x0400
	errorSharingViolation     = syscall.Errno(32)
	errorAccessDenied         = syscall.Errno(5)

	// lockOpenAttempts bounds the retry of a delete-pending leaf, which a
	// concurrent holder's close-then-remove briefly leaves behind.
	lockOpenAttempts  = 32
	lockOpenRetryWait = 2 * time.Millisecond
)

// createLockFileFunc is an injectable seam for testing Windows CreateFile lock acquisition.
var createLockFileFunc = syscall.CreateFile

// acquireOSLockFile opens lockAbs with share mode 0, so any second open by any
// process fails with ERROR_SHARING_VIOLATION while the holder lives and the
// kernel releases the lock when the holder dies. The leaf is opened with
// FILE_FLAG_OPEN_REPARSE_POINT (and never DELETE_ON_CLOSE) so a planted link is
// inspected, not followed, and never deleted. A holder's release closes then
// removes the leaf, and a contender opening in between sees ERROR_ACCESS_DENIED
// (delete pending): that is retried briefly and, if it persists on an existing
// regular leaf, reported as an active recording rather than a failure.
func acquireOSLockFile(lockAbs string) (func(), error) {
	name, err := syscall.UTF16PtrFromString(lockAbs)
	if err != nil {
		return nil, fmt.Errorf("record review: lock path: %w", err)
	}
	var h syscall.Handle
	opened := false
	accessDeniedNoLeafStreak := 0
	for attempt := 0; attempt < lockOpenAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(lockOpenRetryWait)
		}
		if uerr := rejectUnsafeLockLeaf(lockAbs); uerr != nil {
			if errors.Is(uerr, ErrPathEscape) || !errors.Is(uerr, errorAccessDenied) {
				return nil, uerr
			}
			continue // a delete-pending leaf fails the stat itself
		}
		h, err = createLockFileFunc(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
			syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint, 0)
		if err == nil {
			opened = true
			break
		}
		if errors.Is(err, errorSharingViolation) {
			accessDeniedNoLeafStreak = 0
			if uerr := rejectUnsafeLockLeaf(lockAbs); uerr != nil && errors.Is(uerr, ErrPathEscape) {
				return nil, uerr
			}
			continue
		}
		if !errors.Is(err, errorAccessDenied) {
			return nil, fmt.Errorf("record review: open lock file: %w", err)
		}
		if uerr := rejectUnsafeLockLeaf(lockAbs); uerr != nil && errors.Is(uerr, ErrPathEscape) {
			return nil, uerr
		}
		if _, lerr := os.Lstat(lockAbs); errors.Is(lerr, fs.ErrNotExist) {
			accessDeniedNoLeafStreak++
			if accessDeniedNoLeafStreak > 1 {
				// Denied across consecutive retries with no leaf to contend on (for example an ACL on the directory).
				return nil, fmt.Errorf("record review: open lock file: %w", err)
			}
		} else {
			accessDeniedNoLeafStreak = 0
		}
	}
	if !opened {
		return nil, ErrRecordingActive
	}
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("record review: inspect lock file: %w", err)
	}
	if info.FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: review lock file is a reparse point or directory", ErrPathEscape)
	}
	if info.NumberOfLinks > 1 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: review lock file is multiply linked (nlink=%d)", ErrPathEscape, info.NumberOfLinks)
	}
	f := os.NewFile(uintptr(h), lockAbs)

	release := func() {
		// Never unlink a leaf that gained another link while it was held.
		var cur syscall.ByHandleFileInformation
		unlink := syscall.GetFileInformationByHandle(h, &cur) == nil && cur.NumberOfLinks == 1
		_ = f.Close()
		if unlink && rejectUnsafeLockLeaf(lockAbs) == nil {
			_ = os.Remove(lockAbs)
		}
	}
	if err := stampLockOwner(f, release); err != nil {
		return nil, err
	}
	return release, nil
}

// ErrReadContainedOversized reports that a workspace-contained file exceeded the caller's size bound.
var ErrReadContainedOversized = errors.New("contained file exceeds maximum allowed size")

// ErrLeafReplaced reports that a regular leaf file was atomically replaced or disappeared during ReadContainedReviewFile.
var ErrLeafReplaced = errors.New("contained leaf identity changed during read")

// InspectRegularSingleLinkFile verifies that f is an open handle to a regular,
// non-reparse, single-link (nlink == 1) file.
func InspectRegularSingleLinkFile(f *os.File) error {
	return inspectRegularSingleLinkFile(f)
}

func openContainedLeafReadOnly(root *os.Root, leaf string) (*os.File, error) {
	return root.Open(leaf)
}

func resolveContainedRelSegments(workspaceRoot, candidatePath string) (string, []string, error) {
	if workspaceRoot == "" {
		return "", nil, fmt.Errorf("%w: empty workspace root", ErrPathEscape)
	}
	if strings.ContainsRune(candidatePath, 0) || strings.ContainsRune(workspaceRoot, 0) {
		return "", nil, fmt.Errorf("%w: NUL byte in path", ErrPathEscape)
	}
	if runtime.GOOS == "windows" && isWindowsNonLocalOrAmbiguous(candidatePath) {
		return "", nil, fmt.Errorf("%w: %q", ErrPathEscape, candidatePath)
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
	if err := rejectUnsafeNames(rawRel); err != nil {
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
	resolvedWorkspaceRoot, segments, err := resolveContainedRelSegments(workspaceRoot, candidatePath)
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
		maxBytes = maxConsumerFileBytes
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
		return fmt.Errorf("%w: stat file handle: %v", ErrPathEscape, err)
	}
	if !fdStat.Mode().IsRegular() || fdStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%w: opened file is not a regular file", ErrPathEscape)
	}
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); err != nil {
		return fmt.Errorf("%w: inspect log handle: %v", ErrPathEscape, err)
	}
	if info.FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return fmt.Errorf("%w: lifecycle log is a reparse point or directory", ErrPathEscape)
	}
	if info.NumberOfLinks != 1 {
		return fmt.Errorf("%w: lifecycle log is not single-linked (nlink=%d)", ErrPathEscape, info.NumberOfLinks)
	}
	return nil
}

const (
	processQueryLimitedInformation = 0x1000
	stillActiveExitCode            = 259
	errorInvalidParameter          = syscall.Errno(87)
)

var (
	openProcessFunc        = syscall.OpenProcess
	getExitCodeProcessFunc = syscall.GetExitCodeProcess
	closeHandleFunc        = syscall.CloseHandle
)

// IsProcessAlive reports whether pid refers to a currently running OS process.
func IsProcessAlive(pid int) bool {
	if pid <= 0 || uint64(pid) > math.MaxUint32 {
		return false
	}
	h, err := openProcessFunc(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		if errors.Is(err, errorInvalidParameter) {
			return false
		}
		// ERROR_ACCESS_DENIED and any unknown OpenProcess error fail closed as alive/unknown.
		return true
	}
	defer func() { _ = closeHandleFunc(h) }()
	var code uint32
	if err := getExitCodeProcessFunc(h, &code); err != nil {
		return true
	}
	return code == stillActiveExitCode
}

// FindDescendantPIDs returns live process IDs whose parent (or ancestor) is parentPID.
func FindDescendantPIDs(parentPID int) []int {
	if parentPID <= 0 {
		return nil
	}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = syscall.CloseHandle(snap) }()
	childrenOf := map[int][]int{}
	var pe syscall.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := syscall.Process32First(snap, &pe); err != nil {
		return nil
	}
	for {
		pid := int(pe.ProcessID)
		ppid := int(pe.ParentProcessID)
		if pid > 0 && pid != ppid && IsProcessAlive(pid) {
			childrenOf[ppid] = append(childrenOf[ppid], pid)
		}
		if err := syscall.Process32Next(snap, &pe); err != nil {
			break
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
