package safefs

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
)

var isProcessAliveFunc = IsProcessAlive

var ErrCASContentionExhausted = errors.New("CAS_CONTENTION_EXHAUSTED")
var ErrCASConflict = errors.New("CAS conflict")
var ErrCASNoop = errors.New("CAS no-op")

const MaxRetries = 3

type FilePreState struct {
	Exists          bool
	Size            int64
	Mode            fs.FileMode
	ModTimeUnixNano int64
	SHA256Hex       string
	RawBytes        []byte
}

type CASBackoffConfig struct {
	RandBytes        func([]byte) error
	Sleep            func(context.Context, time.Duration) error
	BeforeCheck2     func()
	FileMode         fs.FileMode
	MaxReadBytes     int64
	AdditionalGuards []string
	// ReadOnlyGuards verifies guards without creating locks beside their files.
	ReadOnlyGuards        bool
	AdditionalGuardSHA256 map[string]string
	AdditionalGuardAbsent map[string]bool
	// PublishOrder, when set, must name exactly the batch targets. Locks are
	// still acquired in sorted order; only the write order (and therefore the
	// reverse rollback order) follows it.
	PublishOrder []string
}

type CASWriteResult struct {
	Retries   int
	SHA256Hex string
	RawBytes  []byte
}

var testHookBeforeCaptureLeafLstat func(relPath string)
var testHookAfterCASRename func(relPath string) error
var testHookCaptureFilePreState func(relPath string) error

func CaptureFilePreState(root, relPath string) (FilePreState, error) {
	return captureFilePreState(root, relPath, 0)
}

func captureFilePreState(root, relPath string, maxReadBytes int64) (FilePreState, error) {
	var pre FilePreState
	if relPath == "" || filepath.IsAbs(relPath) || filepath.Clean(relPath) == "." {
		return pre, fmt.Errorf("invalid relative target %q", relPath)
	}
	if _, err := ResolveContainedPath(root, relPath); err != nil {
		return pre, err
	}
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	if testHookCaptureFilePreState != nil {
		if err := testHookCaptureFilePreState(cleanRel); err != nil {
			return pre, err
		}
	}
	parts := strings.Split(cleanRel, "/")
	cur := root
	for _, seg := range parts[:len(parts)-1] {
		if seg == "" || seg == "." || seg == ".." {
			return pre, fmt.Errorf("%w: invalid ancestor segment %q", ErrPathEscape, seg)
		}
		cur = filepath.Join(cur, seg)
		if backlogroot.IsSymlinkOrReparsePoint(cur) {
			return pre, fmt.Errorf("%w: ancestor %q is a symlink or reparse point", ErrPathEscape, seg)
		}
		aInfo, aErr := os.Lstat(cur)
		if errors.Is(aErr, fs.ErrNotExist) {
			return pre, nil
		}
		if aErr != nil {
			return pre, fmt.Errorf("stat ancestor %q: %w", seg, aErr)
		}
		if !aInfo.IsDir() || aInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return pre, fmt.Errorf("%w: ancestor %q is not a directory", ErrPathEscape, seg)
		}
	}

	wsRoot, err := os.OpenRoot(root)
	if err != nil {
		return pre, fmt.Errorf("%w: open workspace root: %v", ErrPathEscape, err)
	}
	defer func() { _ = wsRoot.Close() }()

	if testHookBeforeCaptureLeafLstat != nil {
		testHookBeforeCaptureLeafLstat(cleanRel)
	}
	info, err := wsRoot.Lstat(cleanRel)
	if errors.Is(err, fs.ErrNotExist) {
		return pre, nil
	}
	if err != nil {
		return pre, fmt.Errorf("%w: stat target: %v", ErrPathEscape, err)
	}
	leaf := filepath.Join(root, filepath.FromSlash(cleanRel))
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(leaf) {
		return pre, fmt.Errorf("%w: refusing non-regular or symlinked target %q", ErrPathEscape, relPath)
	}
	if maxReadBytes > 0 && info.Size() > maxReadBytes {
		return pre, fmt.Errorf("target %q exceeds the %d-byte read bound", relPath, maxReadBytes)
	}
	f, err := openContainedLeafReadOnly(wsRoot, cleanRel)
	if err != nil {
		return pre, fmt.Errorf("%w: open target: %v", ErrPathEscape, err)
	}
	defer func() { _ = f.Close() }()
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return pre, err
	}
	opened, err := f.Stat()
	if err != nil {
		return pre, fmt.Errorf("stat open target: %w", err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return pre, fmt.Errorf("target changed while opening: %w", ErrCASConflict)
	}
	var data []byte
	if maxReadBytes > 0 {
		data, err = io.ReadAll(io.LimitReader(f, maxReadBytes+1))
	} else {
		data, err = io.ReadAll(f)
	}
	if err != nil {
		return pre, fmt.Errorf("read target: %w", err)
	}
	if maxReadBytes > 0 && int64(len(data)) > maxReadBytes {
		return pre, fmt.Errorf("target %q exceeds the %d-byte read bound", relPath, maxReadBytes)
	}
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return pre, err
	}
	after, err := wsRoot.Lstat(cleanRel)
	if err != nil || !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return pre, fmt.Errorf("target changed while reading: %w", ErrCASConflict)
	}
	sum := sha256.Sum256(data)
	return FilePreState{Exists: true, Size: info.Size(), Mode: info.Mode(), ModTimeUnixNano: info.ModTime().UnixNano(), SHA256Hex: hex.EncodeToString(sum[:]), RawBytes: data}, nil
}

func computeBackoffDelay(retry int, randBytes func([]byte) error) time.Duration {
	if retry < 1 {
		retry = 1
	}
	if retry > MaxRetries {
		retry = MaxRetries
	}
	if randBytes == nil {
		randBytes = func(b []byte) error { _, err := rand.Read(b); return err }
	}
	var b [8]byte
	if err := randBytes(b[:]); err != nil {
		clear(b[:])
	}
	base := 100 * time.Millisecond
	for i := 1; i < retry; i++ {
		base *= 4
	}
	return base + time.Duration(binary.LittleEndian.Uint64(b[:])%uint64(50*time.Millisecond))
}

// CASWriteWithBackoff serializes cooperating writers using .<base>.lock.
// Check 2 narrows, but cannot eliminate, the race with uncooperative writers
// between verification and rename. Preserving such edits requires U1
// FOREIGN_FILE_OVERLAP ownership and explicit operator writer exclusion.
func CASWriteWithBackoff(ctx context.Context, root, relPath string, cfg CASBackoffConfig, mutate func(FilePreState) ([]byte, error)) (CASWriteResult, error) {
	var result CASWriteResult
	if mutate == nil {
		return result, errors.New("nil CAS mutation")
	}
	err := casBatch(ctx, root, []string{relPath}, cfg, func(pre map[string]FilePreState) (map[string][]byte, error) {
		data, err := mutate(pre[relPath])
		return map[string][]byte{relPath: data}, err
	}, &result)
	return result, err
}

func CASBatchWriteWithBackoff(ctx context.Context, root string, targets []string, cfg CASBackoffConfig, mutateBatch func(map[string]FilePreState) (map[string][]byte, error)) error {
	return casBatch(ctx, root, targets, cfg, mutateBatch, nil)
}

// SharedFileLock coordinates writes to one file across CAS transactions.
type SharedFileLock struct {
	path  string
	info  fs.FileInfo
	token string
}

type abandonedLockRecord struct {
	path  string
	info  os.FileInfo
	token string
}

var abandonedSameProcessLocksMu sync.Mutex
var abandonedSameProcessLocks = make(map[string]abandonedLockRecord)
var removeLeafInRootFunc = func(r *os.Root, name string) error { return r.Remove(name) }
var testHookAfterLockDirOpenRoot func(parentDir string)
var testHookOnSharedLockPublished func(lockPath string)

func verifyPinnedLockParent(parentDir string, dotStat os.FileInfo) error {
	if parentDir == "" || dotStat == nil {
		return fmt.Errorf("%w: nil pinned lock parent argument", ErrPathEscape)
	}
	pathStat, err := os.Lstat(parentDir)
	if err != nil || !pathStat.IsDir() || pathStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		backlogroot.IsSymlinkOrReparsePoint(parentDir) || !os.SameFile(dotStat, pathStat) {
		return fmt.Errorf("%w: pinned lock parent changed identity", ErrPathEscape)
	}
	return nil
}

const maxSharedLockMetadataBytes = 64 * 1024
const sharedLockTempHashBytes = 8

func sharedLockTempPrefix(lockLeaf string) string {
	sum := sha256.Sum256([]byte(lockLeaf))
	return "." + hex.EncodeToString(sum[:sharedLockTempHashBytes]) + ".tmp."
}

func sharedLockTempLeaf(lockLeaf string, pid int, nonceHex string) string {
	return fmt.Sprintf("%s%d.%s", sharedLockTempPrefix(lockLeaf), pid, nonceHex)
}

func sharedLockTempPID(lockLeaf, name string) (int, bool) {
	prefix := sharedLockTempPrefix(lockLeaf)
	if !strings.HasPrefix(name, prefix) {
		return 0, false
	}
	rest := strings.TrimPrefix(name, prefix)
	pidText, nonce, ok := strings.Cut(rest, ".")
	if !ok || pidText == "" || len(nonce) != 32 {
		return 0, false
	}
	for _, r := range nonce {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return 0, false
		}
	}
	pid, err := strconv.Atoi(pidText)
	return pid, err == nil && pid > 0
}

func openPinnedSharedLockParent(parentDir string) (*os.Root, os.FileInfo, error) {
	pathStat, err := os.Lstat(parentDir)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: stat lock parent: %v", ErrPathEscape, err)
	}
	if !pathStat.IsDir() || pathStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(parentDir) {
		return nil, nil, fmt.Errorf("%w: unsafe lock parent %q", ErrPathEscape, parentDir)
	}
	dirRoot, err := os.OpenRoot(parentDir)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: open lock parent: %v", ErrPathEscape, err)
	}
	dirHandle, err := dirRoot.Open(".")
	if err != nil {
		_ = dirRoot.Close()
		return nil, nil, fmt.Errorf("%w: open pinned lock parent handle: %v", ErrPathEscape, err)
	}
	dotStat, statErr := dirHandle.Stat()
	_ = dirHandle.Close()
	if statErr != nil || !os.SameFile(pathStat, dotStat) {
		_ = dirRoot.Close()
		return nil, nil, fmt.Errorf("%w: lock parent changed while opening", ErrPathEscape)
	}
	if testHookAfterLockDirOpenRoot != nil {
		testHookAfterLockDirOpenRoot(parentDir)
	}
	if err := verifyPinnedLockParent(parentDir, dotStat); err != nil {
		_ = dirRoot.Close()
		return nil, nil, err
	}
	return dirRoot, dotStat, nil
}

func pruneAbandonedSameProcessLock(lockPath string) {
	cleanPath := filepath.Clean(lockPath)
	abandonedSameProcessLocksMu.Lock()
	for owner, rec := range abandonedSameProcessLocks {
		if rec.path == cleanPath {
			delete(abandonedSameProcessLocks, owner)
		}
	}
	abandonedSameProcessLocksMu.Unlock()
}

func abandonedSameProcessLockFor(lockPath, owner string, info os.FileInfo) (abandonedLockRecord, bool) {
	abandonedSameProcessLocksMu.Lock()
	defer abandonedSameProcessLocksMu.Unlock()
	for key, rec := range abandonedSameProcessLocks {
		if rec.path == filepath.Clean(lockPath) && hmac.Equal([]byte(key), []byte(owner)) &&
			hmac.Equal([]byte(rec.token), []byte(owner)) && os.SameFile(rec.info, info) {
			return rec, true
		}
	}
	return abandonedLockRecord{}, false
}

func registerAbandonedSameProcessLock(lockPath, owner string, info os.FileInfo) {
	abandonedSameProcessLocksMu.Lock()
	abandonedSameProcessLocks[owner] = abandonedLockRecord{
		path:  filepath.Clean(lockPath),
		info:  info,
		token: owner,
	}
	abandonedSameProcessLocksMu.Unlock()
}

func deleteAbandonedSameProcessLock(owner string) {
	abandonedSameProcessLocksMu.Lock()
	delete(abandonedSameProcessLocks, owner)
	abandonedSameProcessLocksMu.Unlock()
}

func removeLockTempLeafInRoot(dirRoot *os.Root, leaf string) error {
	err := removeLeafInRootFunc(dirRoot, leaf)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("remove temporary lock leaf %q: %w", leaf, err)
}

func removeLockTempLeafBestEffortInRoot(dirRoot *os.Root, leaf string) error {
	err := removeLockTempLeafInRoot(dirRoot, leaf)
	if err == nil {
		return nil
	}
	fallbackErr := dirRoot.Remove(leaf)
	if fallbackErr == nil || errors.Is(fallbackErr, fs.ErrNotExist) {
		return err
	}
	return errors.Join(err, fmt.Errorf("fallback remove temporary lock leaf %q: %w", leaf, fallbackErr))
}

func removeLockLeafWithRetry(dirRoot *os.Root, leaf string) error {
	const maxAttempts = 6
	for attempt := 0; attempt < maxAttempts; attempt++ {
		err := removeLeafInRootFunc(dirRoot, leaf)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if attempt < maxAttempts-1 && isTransientRenameError(err) {
			time.Sleep(windowsRenameBackoffs[attempt])
			continue
		}
		return err
	}
	return nil
}

func rollbackPublishedLockLeafInRoot(dirRoot *os.Root, lockLeaf string, publishedInfo os.FileInfo) error {
	cur, err := dirRoot.Lstat(lockLeaf)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("stat published lock leaf: %w", err)
	case !os.SameFile(publishedInfo, cur):
		return nil
	}
	return removeLockLeafWithRetry(dirRoot, lockLeaf)
}

func sameOrEmptyHost(lockHost, curHost string) bool {
	lh := strings.TrimSpace(lockHost)
	if lh == "" {
		return true
	}
	ch := strings.TrimSpace(curHost)
	return ch != "" && strings.EqualFold(lh, ch)
}

func inspectContainedRegularLeaf(dirRoot *os.Root, leaf, fullPath string) (os.FileInfo, error) {
	st, err := dirRoot.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(fullPath) {
		return nil, fmt.Errorf("%w: unsafe lock leaf %q", ErrPathEscape, fullPath)
	}
	return st, nil
}

// TryRecoverStaleSharedFileLock removes stale shared-lock publications and
// interrupted temporary leaves while preserving genuine live locks.
func TryRecoverStaleSharedFileLock(lockPath string) (bool, error) {
	cleanLockPath := filepath.Clean(lockPath)
	if cleanLockPath == "" || cleanLockPath == "." {
		return false, fmt.Errorf("%w: empty lock path", ErrPathEscape)
	}
	parentDir := filepath.Dir(cleanLockPath)
	lockLeaf := filepath.Base(cleanLockPath)
	if lockLeaf == "" || lockLeaf == "." || lockLeaf == ".." {
		return false, fmt.Errorf("%w: invalid lock path %q", ErrPathEscape, lockPath)
	}
	_, err := os.Lstat(parentDir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrPathEscape, err)
	}
	dirRoot, dotStat, err := openPinnedSharedLockParent(parentDir)
	if err != nil {
		return false, err
	}
	defer func() { _ = dirRoot.Close() }()

	// A missing lock still may have an interrupted, unlinked temporary leaf.
	if _, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath); errors.Is(err, fs.ErrNotExist) {
		pruneAbandonedSameProcessLock(cleanLockPath)
	}

	releaseRecover, gerr := AcquireRootedFileLock(dirRoot, lockLeaf+".recover")
	if errors.Is(gerr, ErrRecordingActive) {
		return false, nil
	}
	if gerr != nil {
		return false, gerr
	}
	defer releaseRecover()

	return tryRecoverStaleSharedFileLockLocked(dirRoot, parentDir, dotStat, cleanLockPath)
}

func recoverSharedLockTempLeaves(dirRoot *os.Root, parentDir string, dotStat os.FileInfo, lockPath string) (bool, error) {
	lockLeaf := filepath.Base(lockPath)
	lockInfo, lockErr := inspectContainedRegularLeaf(dirRoot, lockLeaf, lockPath)
	switch {
	case errors.Is(lockErr, fs.ErrNotExist):
		lockInfo = nil
	case lockErr != nil:
		return false, lockErr
	}

	dir, err := dirRoot.Open(".")
	if err != nil {
		return false, fmt.Errorf("%w: enumerate lock temporaries: %v", ErrPathEscape, err)
	}
	entries, readErr := dir.ReadDir(-1)
	_ = dir.Close()
	if readErr != nil {
		return false, fmt.Errorf("%w: enumerate lock temporaries: %v", ErrPathEscape, readErr)
	}

	recovered := false
	for _, entry := range entries {
		name := entry.Name()
		pid, matches := sharedLockTempPID(lockLeaf, name)
		if !strings.HasPrefix(name, sharedLockTempPrefix(lockLeaf)) {
			continue
		}
		if !matches {
			return false, fmt.Errorf("%w: malformed temporary lock leaf %q", ErrPathEscape, name)
		}
		tmpInfo, err := dirRoot.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !tmpInfo.Mode().IsRegular() || tmpInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return false, fmt.Errorf("%w: unsafe temporary lock leaf %q", ErrPathEscape, name)
		}
		tf, err := openContainedLeafReadOnly(dirRoot, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("%w: open temporary lock leaf %q: %v", ErrPathEscape, name, err)
		}
		tfStat, statErr := tf.Stat()
		if statErr != nil || !os.SameFile(tmpInfo, tfStat) {
			_ = tf.Close()
			return false, fmt.Errorf("%w: temporary lock leaf changed while opening", ErrPathEscape)
		}

		twin := lockInfo != nil && os.SameFile(lockInfo, tmpInfo)
		if twin {
			links, err := isSingleOrTwinLink(tf, 2)
			_ = tf.Close()
			if err != nil {
				return false, err
			}
			if links == 0 {
				continue
			}
		} else {
			err = InspectRegularSingleLinkFile(tf)
			_ = tf.Close()
			if err != nil {
				return false, err
			}
		}

		if !twin && isProcessAliveFunc(pid) {
			continue
		}
		if err := verifyPinnedLockParent(parentDir, dotStat); err != nil {
			return false, err
		}
		post, err := dirRoot.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !os.SameFile(tfStat, post) {
			continue
		}
		if err := removeLockTempLeafInRoot(dirRoot, name); err != nil {
			return false, err
		}
		recovered = true
	}

	return recovered, verifyPinnedLockParent(parentDir, dotStat)
}

func tryRecoverStaleSharedFileLockLocked(dirRoot *os.Root, parentDir string, dotStat os.FileInfo, lockPath string) (bool, error) {
	cleanLockPath := filepath.Clean(lockPath)
	lockLeaf := filepath.Base(cleanLockPath)
	if err := verifyPinnedLockParent(parentDir, dotStat); err != nil {
		return false, err
	}

	recoveredTemp, err := recoverSharedLockTempLeaves(dirRoot, parentDir, dotStat, cleanLockPath)
	if err != nil {
		return false, err
	}

	preSt, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
	if errors.Is(err, fs.ErrNotExist) {
		pruneAbandonedSameProcessLock(cleanLockPath)
		return recoveredTemp, nil
	}
	if err != nil {
		return false, err
	}

	f, err := openContainedLeafReadOnly(dirRoot, lockLeaf)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: open lock leaf: %v", ErrPathEscape, err)
	}
	links, linkErr := isSingleOrTwinLink(f, 1)
	fdStat, statErr := f.Stat()
	if linkErr != nil || links == 0 {
		_ = f.Close()
		if linkErr != nil {
			return false, linkErr
		}
		return false, nil
	}
	if statErr != nil {
		_ = f.Close()
		return false, fmt.Errorf("stat lock leaf: %w", statErr)
	}
	if !os.SameFile(preSt, fdStat) {
		_ = f.Close()
		return false, nil
	}

	data, readErr := io.ReadAll(io.LimitReader(f, maxSharedLockMetadataBytes+1))
	closeErr := f.Close()
	if readErr != nil {
		return false, fmt.Errorf("read lock leaf: %w", readErr)
	}
	if closeErr != nil {
		return false, fmt.Errorf("close lock leaf: %w", closeErr)
	}
	if len(data) > maxSharedLockMetadataBytes {
		return false, nil
	}

	var meta struct {
		OwnerDigest string `json:"owner_digest"`
		PID         int    `json:"pid"`
		Host        string `json:"host"`
	}
	if json.Unmarshal(data, &meta) != nil {
		return false, nil
	}
	currentHost, _ := os.Hostname()

	postSt, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !os.SameFile(fdStat, postSt) {
		return false, nil
	}

	if meta.OwnerDigest != "" && meta.PID == os.Getpid() && sameOrEmptyHost(meta.Host, currentHost) {
		if _, abandoned := abandonedSameProcessLockFor(cleanLockPath, meta.OwnerDigest, fdStat); abandoned {
			if err := verifyPinnedLockParent(parentDir, dotStat); err != nil {
				return false, err
			}
			if err := removeLockLeafWithRetry(dirRoot, lockLeaf); err != nil {
				return false, fmt.Errorf("remove abandoned same-process lock: %w", err)
			}
			deleteAbandonedSameProcessLock(meta.OwnerDigest)
			return true, nil
		}
	}

	if meta.OwnerDigest == "" || meta.PID <= 0 || !sameOrEmptyHost(meta.Host, currentHost) || isProcessAliveFunc(meta.PID) {
		return false, nil
	}
	if err := verifyPinnedLockParent(parentDir, dotStat); err != nil {
		return false, err
	}
	postSt, err = inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !os.SameFile(fdStat, postSt) {
		return false, nil
	}
	if err := removeLockLeafWithRetry(dirRoot, lockLeaf); err != nil {
		return false, fmt.Errorf("remove stale lock: %w", err)
	}
	return true, nil
}

// AcquireSharedFileLock acquires the per-file lock used by CAS writes.
func AcquireSharedFileLock(path string) (*SharedFileLock, error) {
	lockPath := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock")
	cleanLockPath := filepath.Clean(lockPath)
	parentDir := filepath.Dir(cleanLockPath)
	lockLeaf := filepath.Base(cleanLockPath)
	dirRoot, dotStat, err := openPinnedSharedLockParent(parentDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dirRoot.Close() }()

	releaseRecover, err := AcquireRootedFileLock(dirRoot, lockLeaf+".recover")
	if errors.Is(err, ErrRecordingActive) {
		return nil, ErrRecordingActive
	}
	if err != nil {
		return nil, err
	}
	defer releaseRecover()

	preSt, lerr := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
	if lerr == nil && preSt != nil {
		// Recovery is attempted before publication, including on a crashed twin link.
	} else if errors.Is(lerr, fs.ErrNotExist) {
		pruneAbandonedSameProcessLock(cleanLockPath)
	} else {
		return nil, lerr
	}
	_, recErr := tryRecoverStaleSharedFileLockLocked(dirRoot, parentDir, dotStat, cleanLockPath)
	if recErr != nil {
		return nil, recErr
	}
	if _, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath); err == nil {
		return nil, ErrRecordingActive
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, fmt.Errorf("lock token: %w", err)
	}
	digest := sha256.Sum256(token[:])
	owner := hex.EncodeToString(digest[:])
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, fmt.Errorf("lock temp nonce: %w", err)
	}
	tmpLeaf := sharedLockTempLeaf(lockLeaf, os.Getpid(), hex.EncodeToString(nonce[:]))
	tf, err := dirRoot.OpenFile(tmpLeaf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create temporary lock: %w", err)
	}
	closed := false
	cleanupTemp := func() error {
		if !closed {
			_ = tf.Close()
			closed = true
		}
		return removeLockTempLeafInRoot(dirRoot, tmpLeaf)
	}

	currentHost, _ := os.Hostname()
	metadata, err := json.Marshal(map[string]any{"owner_digest": owner, "pid": os.Getpid(), "host": currentHost, "agent": "gsd", "timestamp": time.Now().UTC().Format(time.RFC3339Nano)})
	if err == nil {
		_, err = tf.Write(append(metadata, '\n'))
	}
	if err == nil {
		err = tf.Sync()
	}
	info, statErr := tf.Stat()
	closeErr := tf.Close()
	closed = true
	if statErr != nil {
		return nil, errors.Join(fmt.Errorf("stat temporary lock: %w", statErr), cleanupTemp())
	}
	if err = errors.Join(err, closeErr); err != nil {
		return nil, errors.Join(fmt.Errorf("write temporary lock: %w", err), cleanupTemp())
	}
	tfCheck, openErr := openContainedLeafReadOnly(dirRoot, tmpLeaf)
	if openErr != nil {
		_ = cleanupTemp()
		return nil, fmt.Errorf("open temporary lock for verification: %w", openErr)
	}
	tempInspectErr := InspectRegularSingleLinkFile(tfCheck)
	_ = tfCheck.Close()
	if tempInspectErr != nil {
		_ = cleanupTemp()
		return nil, tempInspectErr
	}

	if err := verifyPinnedLockParent(parentDir, dotStat); err != nil {
		return nil, errors.Join(err, cleanupTemp())
	}
	linkErr := linkLeafInPinnedDir(dirRoot, parentDir, dotStat, tmpLeaf, lockLeaf, info)
	if linkErr != nil {
		rollbackErr := rollbackPublishedLockLeafInRoot(dirRoot, lockLeaf, info)
		tempErr := removeLockTempLeafBestEffortInRoot(dirRoot, tmpLeaf)
		if rollbackErr != nil {
			registerAbandonedSameProcessLock(cleanLockPath, owner, info)
		}
		if errors.Is(linkErr, fs.ErrExist) {
			return nil, errors.Join(ErrRecordingActive, tempErr, rollbackErr)
		}
		return nil, errors.Join(linkErr, tempErr, rollbackErr)
	}
	unlinkErr := removeLockTempLeafInRoot(dirRoot, tmpLeaf)
	postParentErr := verifyPinnedLockParent(parentDir, dotStat)
	var publishErr error
	if postParentErr == nil {
		pf, err := openContainedLeafReadOnly(dirRoot, lockLeaf)
		if err != nil {
			publishErr = fmt.Errorf("open published lock: %w", err)
		} else {
			if err := InspectRegularSingleLinkFile(pf); err != nil {
				publishErr = err
			}
			postInfo, statErr := pf.Stat()
			_ = pf.Close()
			if statErr != nil {
				publishErr = errors.Join(publishErr, fmt.Errorf("stat published lock: %w", statErr))
			} else if !os.SameFile(info, postInfo) {
				publishErr = errors.Join(publishErr, fmt.Errorf("%w: published lock changed identity", ErrPathEscape))
			}
		}
		leafInfo, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
		if err != nil || !os.SameFile(info, leafInfo) {
			publishErr = errors.Join(publishErr, fmt.Errorf("%w: published lock changed identity", ErrPathEscape))
		}
	}
	publishErr = errors.Join(unlinkErr, postParentErr, publishErr)
	if publishErr != nil {
		rollbackErr := rollbackPublishedLockLeafInRoot(dirRoot, lockLeaf, info)
		tempErr := removeLockTempLeafBestEffortInRoot(dirRoot, tmpLeaf)
		if rollbackErr != nil {
			registerAbandonedSameProcessLock(cleanLockPath, owner, info)
		}
		return nil, errors.Join(fmt.Errorf("publish lock: %w", publishErr), rollbackErr, tempErr)
	}
	if testHookOnSharedLockPublished != nil {
		testHookOnSharedLockPublished(cleanLockPath)
	}
	return &SharedFileLock{path: cleanLockPath, info: info, token: owner}, nil
}

// Release removes the lock if still owned by this transaction.
func (l *SharedFileLock) Release() error {
	if l == nil {
		return errors.New("invalid shared lock handle")
	}
	return VerifyAndRemoveOwnedLockFile(l.path, l.info, l.token)
}

func checkOwnedLockInRoot(dirRoot *os.Root, lockPath string, expectedInfo fs.FileInfo, expectedToken string) error {
	if expectedInfo == nil || expectedToken == "" {
		return errors.New("invalid shared lock handle")
	}
	leaf := filepath.Base(lockPath)
	info, err := inspectContainedRegularLeaf(dirRoot, leaf, lockPath)
	if err != nil {
		return fmt.Errorf("lock ownership check: %w", err)
	}
	if !os.SameFile(expectedInfo, info) {
		return errors.New("lock ownership changed")
	}
	f, err := openContainedLeafReadOnly(dirRoot, leaf)
	if err != nil {
		return fmt.Errorf("read owned lock: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
	}()
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return fmt.Errorf("lock ownership check: %w", err)
	}
	fdStat, err := f.Stat()
	if err != nil || !os.SameFile(expectedInfo, fdStat) {
		return errors.New("lock ownership changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSharedLockMetadataBytes+1))
	_ = f.Close()
	closed = true
	if err != nil {
		return fmt.Errorf("read owned lock: %w", err)
	}
	if len(data) > maxSharedLockMetadataBytes {
		return errors.New("owned lock exceeds maximum metadata size")
	}
	var metadata struct {
		OwnerDigest string `json:"owner_digest"`
	}
	if json.Unmarshal(data, &metadata) != nil || !hmac.Equal([]byte(metadata.OwnerDigest), []byte(expectedToken)) {
		return errors.New("lock owner digest changed")
	}
	after, err := inspectContainedRegularLeaf(dirRoot, leaf, lockPath)
	if err != nil || !os.SameFile(expectedInfo, after) {
		return errors.New("lock ownership changed before release")
	}
	return nil
}

// VerifyAndRemoveOwnedLockFile verifies single-link identity and owner_digest
// inside the lock's parent os.Root and removes the lock leaf, retrying brief
// Windows sharing violations caused by concurrent stale-lock inspection.
func VerifyAndRemoveOwnedLockFile(lockPath string, expectedInfo fs.FileInfo, expectedToken string) error {
	cleanPath := filepath.Clean(lockPath)
	dirRoot, dotStat, err := openPinnedSharedLockParent(filepath.Dir(cleanPath))
	if err != nil {
		return fmt.Errorf("lock ownership root: %w", err)
	}
	defer func() { _ = dirRoot.Close() }()

	leaf := filepath.Base(cleanPath)
	const maxAttempts = 6
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := verifyPinnedLockParent(filepath.Dir(cleanPath), dotStat); err != nil {
			return err
		}
		if err := checkOwnedLockInRoot(dirRoot, cleanPath, expectedInfo, expectedToken); err != nil {
			return err
		}
		err := removeLeafInRootFunc(dirRoot, leaf)
		if err == nil {
			return nil
		}
		if attempt < maxAttempts-1 && isTransientRenameError(err) {
			time.Sleep(windowsRenameBackoffs[attempt])
			continue
		}
		return fmt.Errorf("remove owned lock: %w", err)
	}
	return nil
}

// CheckOwnership verifies that the lock still belongs to this transaction.
func (l *SharedFileLock) CheckOwnership() error {
	if l == nil || l.info == nil || l.token == "" {
		return errors.New("invalid shared lock handle")
	}
	cleanPath := filepath.Clean(l.path)
	dirRoot, dotStat, err := openPinnedSharedLockParent(filepath.Dir(cleanPath))
	if err != nil {
		return fmt.Errorf("lock ownership root: %w", err)
	}
	defer func() { _ = dirRoot.Close() }()
	if err := verifyPinnedLockParent(filepath.Dir(cleanPath), dotStat); err != nil {
		return err
	}
	return checkOwnedLockInRoot(dirRoot, cleanPath, l.info, l.token)
}

// SameFilePreState compares two file versions for a CAS write.
func SameFilePreState(a, b FilePreState) bool {
	return a.Exists == b.Exists && a.Size == b.Size && a.Mode == b.Mode &&
		a.ModTimeUnixNano == b.ModTimeUnixNano && a.SHA256Hex == b.SHA256Hex
}

// CASFilePerm selects the permissions carried forward by a CAS write.
func CASFilePerm(mode fs.FileMode) fs.FileMode {
	return mode & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
}

// WaitCASRetry waits for the configured CAS retry delay or cancellation.
func WaitCASRetry(ctx context.Context, cfg CASBackoffConfig, retry int) error {
	d := computeBackoffDelay(retry, cfg.RandBytes)
	if cfg.Sleep != nil {
		return cfg.Sleep(ctx, d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func casBatch(ctx context.Context, root string, targets []string, cfg CASBackoffConfig, mutate func(map[string]FilePreState) (map[string][]byte, error), result *CASWriteResult) error {
	if len(targets) == 0 || mutate == nil {
		return errors.New("empty CAS batch or mutation")
	}
	order := append([]string(nil), targets...)
	sort.Strings(order)
	publish := order
	if len(cfg.PublishOrder) > 0 {
		publish = append([]string(nil), cfg.PublishOrder...)
		requested := append([]string(nil), publish...)
		sort.Strings(requested)
		if !slices.Equal(requested, order) {
			return errors.New("CAS publish order must name exactly the batch targets")
		}
	}
	guards := append([]string(nil), cfg.AdditionalGuards...)
	sort.Strings(guards)
	allOrder := append(append([]string(nil), order...), guards...)
	sort.Strings(allOrder)
	paths := make(map[string]string, len(order))
	seen := make(map[string]bool, len(order))
	for _, name := range allOrder {
		if name == "" || filepath.IsAbs(name) || filepath.Clean(name) == "." {
			return fmt.Errorf("invalid relative target %q", name)
		}
		path, err := ResolveContainedPath(root, name)
		if err != nil {
			return err
		}
		key := filepath.Clean(path)
		if strings.EqualFold(filepath.VolumeName(key), filepath.VolumeName(root)) && os.PathSeparator == '\\' {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return fmt.Errorf("duplicate CAS target %q", name)
		}
		seen[key], paths[name] = true, path
	}
	for retry := 0; retry <= MaxRetries; retry++ {
		if result != nil {
			result.Retries = retry
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		err := casAttempt(ctx, root, order, publish, guards, paths, cfg, mutate, result)
		if err == nil {
			return nil
		}
		if errors.Is(err, ErrCASRollbackTerminal) {
			return err
		}
		if !errors.Is(err, ErrRecordingActive) && !errors.Is(err, ErrCASConflict) {
			return err
		}
		if retry == MaxRetries {
			return fmt.Errorf("%w: %v", ErrCASContentionExhausted, err)
		}
		if err := WaitCASRetry(ctx, cfg, retry+1); err != nil {
			return err
		}
	}
	return ErrCASContentionExhausted
}

func casAttempt(ctx context.Context, root string, order, publish, guards []string, paths map[string]string, cfg CASBackoffConfig, mutate func(map[string]FilePreState) (map[string][]byte, error), result *CASWriteResult) (err error) {
	if result != nil {
		result.RawBytes = nil
		result.SHA256Hex = ""
	}
	allOrder := append(append([]string(nil), order...), guards...)
	pre := make(map[string]FilePreState, len(allOrder))
	for _, name := range allOrder {
		pre[name], err = captureFilePreState(root, name, cfg.MaxReadBytes)
		if err != nil {
			return err
		}
		if expected := cfg.AdditionalGuardSHA256[name]; expected != "" && (!pre[name].Exists || pre[name].SHA256Hex != expected) {
			return fmt.Errorf("CAS guard %q does not match the expected bytes", name)
		}
		if cfg.AdditionalGuardAbsent[name] && pre[name].Exists {
			return fmt.Errorf("CAS guard %q must remain absent", name)
		}
	}
	mutationPre := make(map[string]FilePreState, len(pre))
	for name, snapshot := range pre {
		snapshot.RawBytes = append([]byte(nil), snapshot.RawBytes...)
		mutationPre[name] = snapshot
	}
	candidates, err := mutate(mutationPre)
	noop := errors.Is(err, ErrCASNoop)
	if err != nil && !noop {
		return err
	}
	if !noop && len(candidates) != len(order) {
		return errors.New("CAS batch must produce exactly one value per target")
	}
	normalizedCandidates := make(map[string][]byte, len(order))
	for _, name := range order {
		if !noop {
			if _, ok := candidates[name]; !ok {
				return fmt.Errorf("missing candidate for %q", name)
			}
			normalizedCandidates[name] = NormalizeManagedTextBytes(paths[name], candidates[name])
			if cfg.MaxReadBytes > 0 && int64(len(normalizedCandidates[name])) > cfg.MaxReadBytes {
				return fmt.Errorf("candidate %q exceeds the %d-byte publication bound", name, cfg.MaxReadBytes)
			}
		}
	}
	locks := make([]*SharedFileLock, 0, len(allOrder))
	defer func() {
		for i := len(locks) - 1; i >= 0; i-- {
			if releaseErr := locks[i].Release(); releaseErr != nil {
				err = fmt.Errorf("CAS lock release failed: %v; operation: %w", releaseErr, err)
			}
		}
	}()
	lockOrder := allOrder
	if cfg.ReadOnlyGuards {
		lockOrder = order
	}
	for _, name := range lockOrder {
		lockTarget := paths[name]
		if cfg.AdditionalGuardAbsent[name] {
			if _, statErr := os.Stat(filepath.Dir(lockTarget)); errors.Is(statErr, fs.ErrNotExist) {
				sum := sha256.Sum256([]byte(filepath.ToSlash(name)))
				lockTarget = filepath.Join(root, ".gsd-cas-absence-"+hex.EncodeToString(sum[:8]))
			}
		}
		lock, lockErr := AcquireSharedFileLock(lockTarget)
		if lockErr != nil {
			return lockErr
		}
		locks = append(locks, lock)
	}
	verifyLockedDecisionFor := func(expected map[string]FilePreState) error {
		for _, lock := range locks {
			if e := lock.CheckOwnership(); e != nil {
				return fmt.Errorf("CAS lock lost: %w", e)
			}
		}
		for _, name := range allOrder {
			resolved, e := ResolveContainedPath(root, name)
			if e != nil {
				return e
			}
			if resolved != paths[name] {
				return ErrCASConflict
			}
			current, e := captureFilePreState(root, name, cfg.MaxReadBytes)
			if e != nil {
				return e
			}
			if !SameFilePreState(expected[name], current) {
				return ErrCASConflict
			}
		}
		return nil
	}
	verifyLockedDecision := func() error { return verifyLockedDecisionFor(pre) }
	if cfg.BeforeCheck2 != nil {
		cfg.BeforeCheck2()
	}
	if checkErr := verifyLockedDecision(); checkErr != nil {
		return checkErr
	}
	if noop {
		if len(order) != 1 || result == nil {
			return errors.New("CAS no-op requires exactly one target")
		}
		result.SHA256Hex = pre[order[0]].SHA256Hex
		result.RawBytes = append([]byte(nil), pre[order[0]].RawBytes...)
		return nil
	}
	written := make([]string, 0, len(order))
	post := make(map[string]FilePreState, len(order))
	pins := make(map[string]*managedWritePin, len(order))
	for _, name := range order {
		pin, pinErr := openManagedWritePin(root, name)
		if pinErr != nil {
			return pinErr
		}
		pins[name] = pin
	}
	defer func() {
		for _, pin := range pins {
			pin.close()
		}
	}()
	rollback := func(cause error) error {
		terminal := func(message string, rollbackErr error) error {
			joined := errors.Join(ErrCASRollbackTerminal, cause)
			if rollbackErr != nil {
				joined = errors.Join(joined, rollbackErr)
			}
			return fmt.Errorf("%s: %w", message, joined)
		}
		for i := len(written) - 1; i >= 0; i-- {
			name := written[i]
			current, e := captureFilePreState(root, name, cfg.MaxReadBytes)
			if e != nil {
				return terminal(fmt.Sprintf("CAS rollback snapshot failed for %q", name), e)
			}
			expectedPost, published := post[name]
			if !published {
				expectedSum := sha256.Sum256(normalizedCandidates[name])
				if !current.Exists || current.SHA256Hex != hex.EncodeToString(expectedSum[:]) {
					return terminal(fmt.Sprintf("CAS rollback refused target %q whose post-rename bytes are not the validated candidate", name), nil)
				}
				expectedPost = current
			}
			if !SameFilePreState(current, expectedPost) {
				return terminal(fmt.Sprintf("CAS rollback refused changed target %q", name), nil)
			}
			rollbackExpected := make(map[string]FilePreState, len(allOrder))
			for _, currentName := range allOrder {
				currentState, currentErr := captureFilePreState(root, currentName, cfg.MaxReadBytes)
				if currentErr != nil {
					return terminal(fmt.Sprintf("CAS rollback snapshot failed for %q", name), currentErr)
				}
				rollbackExpected[currentName] = currentState
			}
			if pre[name].Exists {
				currentInfo, infoErr := pins[name].inspectLeaf()
				if infoErr != nil {
					e = infoErr
				} else {
					e = commitManagedTextOutputAs(pins[name], pre[name].RawBytes, currentInfo, CASFilePerm(pre[name].Mode), func() error {
						return verifyLockedDecisionFor(rollbackExpected)
					})
					if e == nil {
						restored, statErr := pins[name].inspectLeaf()
						if statErr != nil {
							e = statErr
						} else {
							e = managedWriteSetTimes(pins[name], restored, time.Unix(0, pre[name].ModTimeUnixNano))
						}
					}
				}
			} else {
				e = verifyLockedDecisionFor(rollbackExpected)
				if e == nil {
					e = pins[name].verifyAncestors()
				}
				if e == nil {
					e = pins[name].parent.Remove(pins[name].leafName)
				}
				if e == nil {
					e = syncManagedWriteParent(pins[name])
				}
				if e == nil {
					e = pins[name].verifyAncestors()
				}
			}
			if e != nil {
				return terminal(fmt.Sprintf("CAS rollback failed for %q", name), e)
			}
		}
		return cause
	}
	for _, name := range publish {
		expectedBeforeWrite := make(map[string]FilePreState, len(pre))
		for currentName, state := range pre {
			expectedBeforeWrite[currentName] = state
		}
		for writtenName, state := range post {
			expectedBeforeWrite[writtenName] = state
		}
		perm := fs.FileMode(0o600)
		if cfg.FileMode != 0 {
			perm = cfg.FileMode
		}
		if pre[name].Exists {
			perm = CASFilePerm(pre[name].Mode)
		}
		writeErr := commitManagedTextOutputAs(pins[name], normalizedCandidates[name], pins[name].leafStat, perm, func() error {
			if e := ctx.Err(); e != nil {
				return e
			}
			return verifyLockedDecisionFor(expectedBeforeWrite)
		})
		committed := writeErr == nil || errors.Is(writeErr, ErrAtomicWriteCommitted) || errors.Is(writeErr, ErrAtomicWriteParentSync)
		if committed {
			written = append(written, name)
		}
		singleTargetPublished := committed && len(order) == 1
		if singleTargetPublished && testHookAfterCASRename != nil {
			if hookErr := testHookAfterCASRename(name); hookErr != nil {
				return rollback(errors.Join(writeErr, hookErr))
			}
		}
		if writeErr != nil && !errors.Is(writeErr, ErrAtomicWriteParentSync) {
			return rollback(writeErr)
		}
		current, e := captureFilePreState(root, name, cfg.MaxReadBytes)
		if e != nil {
			return rollback(errors.Join(writeErr, fmt.Errorf("CAS post-write verification failed for %q: %w", name, e)))
		}
		sum := sha256.Sum256(normalizedCandidates[name])
		if current.SHA256Hex != hex.EncodeToString(sum[:]) {
			return rollback(errors.Join(writeErr, errors.New("CAS post-write digest mismatch")))
		}
		post[name] = current
		if writeErr != nil {
			return rollback(writeErr)
		}
		if result != nil {
			result.SHA256Hex = current.SHA256Hex
			result.RawBytes = append([]byte(nil), current.RawBytes...)
		}
	}
	for _, name := range guards {
		current, checkErr := captureFilePreState(root, name, cfg.MaxReadBytes)
		if checkErr != nil {
			return rollback(fmt.Errorf("CAS guard verification failed for %q: %w", name, checkErr))
		}
		if !SameFilePreState(pre[name], current) {
			return rollback(fmt.Errorf("CAS guard changed for %q: %w", name, ErrCASConflict))
		}
	}
	return nil
}
