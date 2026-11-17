package ops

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
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
)

var isProcessAliveFunc = IsProcessAlive

var ErrCASContentionExhausted = errors.New("CAS_CONTENTION_EXHAUSTED")
var ErrCASConflict = errors.New("CAS conflict")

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
	RandBytes    func([]byte) error
	Sleep        func(context.Context, time.Duration) error
	BeforeCheck2 func()
}

type CASWriteResult struct {
	Retries   int
	SHA256Hex string
}

var testHookBeforeCaptureLeafLstat func(relPath string)

func CaptureFilePreState(root, relPath string) (FilePreState, error) {
	var pre FilePreState
	if relPath == "" || filepath.IsAbs(relPath) || filepath.Clean(relPath) == "." {
		return pre, fmt.Errorf("invalid relative target %q", relPath)
	}
	if _, err := ResolveContainedPath(root, relPath); err != nil {
		return pre, err
	}
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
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
	data, err := io.ReadAll(f)
	if err != nil {
		return pre, fmt.Errorf("read target: %w", err)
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

type sharedFileLock struct {
	path  string
	info  fs.FileInfo
	token string
}

const maxSharedLockMetadataBytes = 64 * 1024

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

// TryRecoverStaleSharedFileLock inspects an existing shared lock file and removes
// it when it belongs to a dead OS process on the same host.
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
	pInfo, err := os.Lstat(parentDir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrPathEscape, err)
	}
	if !pInfo.IsDir() || pInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(parentDir) {
		return false, fmt.Errorf("%w: unsafe lock parent %q", ErrPathEscape, parentDir)
	}
	dirRoot, err := os.OpenRoot(parentDir)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrPathEscape, err)
	}
	defer func() { _ = dirRoot.Close() }()

	if _, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		if errors.Is(err, ErrPathEscape) {
			return false, err
		}
		return false, fmt.Errorf("%w: %w", ErrPathEscape, err)
	}

	recoverPath := filepath.Join(parentDir, lockLeaf+".recover")
	releaseRecover, gerr := acquireOSLockFile(recoverPath)
	if errors.Is(gerr, ErrRecordingActive) {
		return false, nil
	}
	if gerr != nil {
		return false, gerr
	}
	defer releaseRecover()

	preSt, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		if errors.Is(err, ErrPathEscape) {
			return false, err
		}
		return false, fmt.Errorf("%w: %w", ErrPathEscape, err)
	}

	f, err := openContainedLeafReadOnly(dirRoot, lockLeaf)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrPathEscape, err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
	}()
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return false, err
	}
	fdStat, err := f.Stat()
	if err != nil {
		return false, fmt.Errorf("stat lock leaf: %w", err)
	}
	if !os.SameFile(preSt, fdStat) {
		return false, fmt.Errorf("%w: lock leaf changed while opening", ErrPathEscape)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSharedLockMetadataBytes+1))
	if err != nil {
		return false, fmt.Errorf("read lock leaf: %w", err)
	}
	if closeErr := f.Close(); closeErr != nil {
		return false, fmt.Errorf("close lock leaf: %w", closeErr)
	}
	closed = true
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
	if meta.OwnerDigest == "" || meta.PID <= 0 || !sameOrEmptyHost(meta.Host, currentHost) || isProcessAliveFunc(meta.PID) {
		return false, nil
	}

	postSt, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !os.SameFile(fdStat, postSt) {
		return false, nil
	}

	var tb [6]byte
	_, _ = rand.Read(tb[:])
	tombPath := fmt.Sprintf("%s.stale.%d.%s", cleanLockPath, os.Getpid(), hex.EncodeToString(tb[:]))
	if err := os.Rename(cleanLockPath, tombPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("rename stale lock: %w", err)
	}
	_ = os.Remove(tombPath)
	return true, nil
}

func acquireSharedFileLock(path string) (*sharedFileLock, error) {
	lockPath := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock")
	if info, lerr := os.Lstat(lockPath); lerr == nil {
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(lockPath) {
			return nil, fmt.Errorf("%w: unsafe lock leaf %q", ErrPathEscape, lockPath)
		}
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, fmt.Errorf("lock token: %w", err)
	}
	digest := sha256.Sum256(token[:])
	owner := hex.EncodeToString(digest[:])
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		recovered, recErr := TryRecoverStaleSharedFileLock(lockPath)
		if recErr != nil {
			return nil, recErr
		}
		if !recovered {
			return nil, ErrRecordingActive
		}
		f, err = os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			return nil, ErrRecordingActive
		}
	}
	if err != nil {
		return nil, fmt.Errorf("create lock: %w", err)
	}
	info, statErr := f.Stat()
	lock := &sharedFileLock{path: lockPath, info: info, token: owner}
	currentHost, _ := os.Hostname()
	metadata, err := json.Marshal(map[string]any{"owner_digest": owner, "pid": os.Getpid(), "host": currentHost, "agent": "gsd", "timestamp": time.Now().UTC().Format(time.RFC3339Nano)})
	if err == nil && statErr == nil {
		_, err = f.Write(append(metadata, '\n'))
	}
	if err == nil && statErr == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if statErr != nil {
		return nil, fmt.Errorf("stat lock: %w", statErr)
	}
	if err != nil || closeErr != nil {
		// Metadata may be incomplete, so only remove the file if its identity
		// still matches the file this call created.
		if current, e := os.Lstat(lockPath); e == nil && os.SameFile(info, current) {
			_ = os.Remove(lockPath)
		}
		return nil, fmt.Errorf("write lock: %w", errors.Join(err, closeErr))
	}
	return lock, nil
}

func (l *sharedFileLock) release() error {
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
	dirRoot, err := os.OpenRoot(filepath.Dir(cleanPath))
	if err != nil {
		return fmt.Errorf("lock ownership root: %w", err)
	}
	defer func() { _ = dirRoot.Close() }()

	leaf := filepath.Base(cleanPath)
	const maxAttempts = 6
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := checkOwnedLockInRoot(dirRoot, cleanPath, expectedInfo, expectedToken); err != nil {
			return err
		}
		err := dirRoot.Remove(leaf)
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

func (l *sharedFileLock) checkOwnership() error {
	if l == nil || l.info == nil || l.token == "" {
		return errors.New("invalid shared lock handle")
	}
	cleanPath := filepath.Clean(l.path)
	dirRoot, err := os.OpenRoot(filepath.Dir(cleanPath))
	if err != nil {
		return fmt.Errorf("lock ownership root: %w", err)
	}
	defer func() { _ = dirRoot.Close() }()
	return checkOwnedLockInRoot(dirRoot, cleanPath, l.info, l.token)
}

func sameCAS(a, b FilePreState) bool {
	return a.Exists == b.Exists && a.Size == b.Size && a.Mode == b.Mode &&
		a.ModTimeUnixNano == b.ModTimeUnixNano && a.SHA256Hex == b.SHA256Hex
}

func casFilePerm(mode fs.FileMode) fs.FileMode {
	return mode & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
}

func casSleep(ctx context.Context, cfg CASBackoffConfig, retry int) error {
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
	paths := make(map[string]string, len(order))
	seen := make(map[string]bool, len(order))
	for _, name := range order {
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
		err := casAttempt(ctx, root, order, paths, cfg, mutate, result)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrRecordingActive) && !errors.Is(err, ErrCASConflict) {
			return err
		}
		if retry == MaxRetries {
			return fmt.Errorf("%w: %v", ErrCASContentionExhausted, err)
		}
		if err := casSleep(ctx, cfg, retry+1); err != nil {
			return err
		}
	}
	return ErrCASContentionExhausted
}

func casAttempt(ctx context.Context, root string, order []string, paths map[string]string, cfg CASBackoffConfig, mutate func(map[string]FilePreState) (map[string][]byte, error), result *CASWriteResult) (err error) {
	pre := make(map[string]FilePreState, len(order))
	for _, name := range order {
		pre[name], err = CaptureFilePreState(root, name)
		if err != nil {
			return err
		}
	}
	mutationPre := make(map[string]FilePreState, len(pre))
	for name, snapshot := range pre {
		snapshot.RawBytes = append([]byte(nil), snapshot.RawBytes...)
		mutationPre[name] = snapshot
	}
	candidates, err := mutate(mutationPre)
	if err != nil {
		return err
	}
	if len(candidates) != len(order) {
		return errors.New("CAS batch must produce exactly one value per target")
	}
	for _, name := range order {
		if _, ok := candidates[name]; !ok {
			return fmt.Errorf("missing candidate for %q", name)
		}
	}
	locks := make([]*sharedFileLock, 0, len(order))
	defer func() {
		for i := len(locks) - 1; i >= 0; i-- {
			if releaseErr := locks[i].release(); releaseErr != nil {
				err = fmt.Errorf("CAS lock release failed: %v; operation: %v", releaseErr, err)
			}
		}
	}()
	for _, name := range order {
		lock, lockErr := acquireSharedFileLock(paths[name])
		if lockErr != nil {
			return lockErr
		}
		locks = append(locks, lock)
	}
	for _, name := range order {
		current, checkErr := CaptureFilePreState(root, name)
		if checkErr != nil {
			return checkErr
		}
		if !sameCAS(pre[name], current) {
			return ErrCASConflict
		}
	}
	written := make([]string, 0, len(order))
	post := make(map[string]FilePreState, len(order))
	rollback := func(cause error) error {
		for i := len(written) - 1; i >= 0; i-- {
			name := written[i]
			current, e := CaptureFilePreState(root, name)
			if e != nil || !sameCAS(current, post[name]) {
				return fmt.Errorf("CAS rollback refused changed target %q: %v; original: %v", name, e, cause)
			}
			if pre[name].Exists {
				e = AtomicWriteFile(paths[name], pre[name].RawBytes, casFilePerm(pre[name].Mode))
				if e == nil {
					t := time.Unix(0, pre[name].ModTimeUnixNano)
					e = os.Chtimes(paths[name], t, t)
				}
			} else {
				e = os.Remove(paths[name])
				if e == nil {
					e = syncDirDurable(filepath.Dir(paths[name]))
				}
			}
			if e != nil {
				return fmt.Errorf("CAS rollback failed for %q: %v; original: %v", name, e, cause)
			}
		}
		return cause
	}
	for _, name := range order {
		perm := fs.FileMode(0o600)
		if pre[name].Exists {
			perm = casFilePerm(pre[name].Mode)
		}
		writeErr := atomicWriteNormalizedChecked(paths[name], candidates[name], perm, func() error {
			if e := ctx.Err(); e != nil {
				return e
			}
			if cfg.BeforeCheck2 != nil {
				cfg.BeforeCheck2()
			}
			for _, lock := range locks {
				if e := lock.checkOwnership(); e != nil {
					return fmt.Errorf("CAS lock lost: %w", e)
				}
			}
			resolved, e := ResolveContainedPath(root, name)
			if e != nil {
				return e
			}
			if resolved != paths[name] {
				return ErrCASConflict
			}
			current, e := CaptureFilePreState(root, name)
			if e != nil {
				return e
			}
			if !sameCAS(pre[name], current) {
				return ErrCASConflict
			}
			return nil
		})
		if writeErr != nil && !errors.Is(writeErr, ErrAtomicWriteParentSync) {
			return rollback(writeErr)
		}
		current, e := CaptureFilePreState(root, name)
		if e != nil {
			return rollback(fmt.Errorf("CAS post-write verification failed for %q: %v", name, e))
		}
		sum := sha256.Sum256(NormalizeManagedTextBytes(paths[name], candidates[name]))
		if current.SHA256Hex != hex.EncodeToString(sum[:]) {
			return rollback(errors.New("CAS post-write digest mismatch"))
		}
		post[name] = current
		written = append(written, name)
		if writeErr != nil {
			return rollback(writeErr)
		}
		if result != nil {
			result.SHA256Hex = current.SHA256Hex
		}
	}
	return nil
}
