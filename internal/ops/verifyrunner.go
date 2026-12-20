package ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	// VerificationReceiptSchemaVersion is the schema version for R4 verification receipts.
	VerificationReceiptSchemaVersion = "1.0.0"
	// DefaultMaxReceiptLogBytes bounds captured stdout/stderr logs in persisted receipts.
	DefaultMaxReceiptLogBytes = 64 * 1024
)

var (
	ErrVerificationCommandVacuous             = errors.New("VERIFICATION_COMMAND_VACUOUS")
	ErrVacuousVerificationRun                 = ErrVerificationCommandVacuous
	ErrVacuousTestRunRefused                  = errors.New("VACUOUS_TEST_RUN_REFUSED")
	ErrVerificationWorkdirInvalid             = errors.New("VERIFICATION_WORKDIR_INVALID")
	ErrVerificationHeadInvalid                = errors.New("VERIFICATION_HEAD_INVALID")
	ErrVerificationTreeStateMismatch          = errors.New("VERIFICATION_TREE_STATE_MISMATCH")
	ErrVerificationHiddenWorktreeFlags        = errors.New("VERIFICATION_HIDDEN_WORKTREE_FLAGS")
	ErrVerificationDirtySubmoduleWorktree     = errors.New("VERIFICATION_DIRTY_SUBMODULE_WORKTREE")
	ErrVerificationDescendantQuiescenceFailed = errors.New("VERIFICATION_DESCENDANT_QUIESCENCE_FAILED")
)

// VerificationSpec configures one supervised verification command execution.
type VerificationSpec struct {
	WorkspaceRoot      string
	WorkingDir         string
	CommandID          string
	Allowlist          []string
	Argv               []string
	Env                []string
	HeadSHA            string
	TreeDigest         string
	Timeout            time.Duration
	MaxOutputBytes     int64
	MaxReceiptLogBytes int
	RequireNonVacuous  bool
	ReceiptRelPath     string
}

// VerificationRunSpec aliases VerificationSpec.
type VerificationRunSpec = VerificationSpec

// VerificationReceipt captures the tree-state-bound result of a verification run.
type VerificationReceipt struct {
	SchemaVersion   string `json:"schema_version"`
	CommandID       string `json:"command_id"`
	HeadSHA         string `json:"head_sha"`
	TreeDigest      string `json:"tree_digest"`
	ExitCode        int    `json:"exit_code"`
	Passed          bool   `json:"passed"`
	VacuousRefused  bool   `json:"vacuous_refused,omitempty"`
	PanicDetected   bool   `json:"panic_detected,omitempty"`
	PanicSummary    string `json:"panic_summary,omitempty"`
	StackTrace      string `json:"stack_trace,omitempty"`
	FailureReason   string `json:"failure_reason,omitempty"`
	StdoutLog       string `json:"stdout_log,omitempty"`
	StderrLog       string `json:"stderr_log,omitempty"`
	StdoutTruncated bool   `json:"stdout_truncated,omitempty"`
	StderrTruncated bool   `json:"stderr_truncated,omitempty"`
	DurationMs      int64  `json:"duration_ms"`
	ReceiptSHA256   string `json:"receipt_sha256"`
}

type supervisedExecResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

var (
	platformSupervisedRunner       func(runCtx context.Context, spec VerificationSpec, resolvedDir string, argv []string) (supervisedExecResult, error)
	isWindowsReparsePointFunc      = func(os.FileInfo) bool { return false }
	attemptBreakawayProcessFunc    func(exe string) error
	testHookDuringTreeDigestWalk   func(relPath, seg string)
	testHookBeforeSubmoduleGitCall func(subRel string)
)

type syncBoundedBuffer struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int64
	overflow *atomic.Bool
	cancel   context.CancelFunc
}

func (b *syncBoundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	room := b.limit - int64(b.buf.Len())
	if int64(len(p)) <= room {
		return b.buf.Write(p)
	}
	if room > 0 {
		_, _ = b.buf.Write(p[:room])
	}
	if !b.overflow.Swap(true) && b.cancel != nil {
		b.cancel()
	}
	return len(p), nil
}

func (b *syncBoundedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

func runPlatformSupervisedFixedArgv(runCtx context.Context, spec VerificationSpec, resolvedDir string, argv []string) (supervisedExecResult, error) {
	if platformSupervisedRunner != nil {
		return platformSupervisedRunner(runCtx, spec, resolvedDir, argv)
	}
	return supervisedExecResult{}, fmt.Errorf("%w: kernel-enforced descendant supervision is not registered on %s", ErrVerificationDescendantQuiescenceFailed, runtime.GOOS)
}

func sanitizedVerifyGitEnv(resolvedWorkspaceRoot string) []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(k)
		if strings.HasPrefix(upper, "GIT_CONFIG") {
			continue
		}
		switch upper {
		case "GIT_DIR",
			"GIT_WORK_TREE",
			"GIT_INDEX_FILE",
			"GIT_COMMON_DIR",
			"GIT_NAMESPACE",
			"GIT_OBJECT_DIRECTORY",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES",
			"GIT_CEILING_DIRECTORIES",
			"GIT_DISCOVERY_ACROSS_FILESYSTEM",
			"GIT_PREFIX":
			continue
		}
		out = append(out, kv)
	}
	ceiling := filepath.Dir(resolvedWorkspaceRoot)
	if ceiling != "" {
		out = append(out, "GIT_CEILING_DIRECTORIES="+ceiling)
	}
	return out
}

func runVerifyGit(ctx context.Context, gitExe, resolvedWorkspaceRoot, dir string, args ...string) ([]byte, error) {
	argv := append([]string{gitExe, "--no-optional-locks"}, args...)
	res, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist:      []string{gitExe},
		Argv:           argv,
		Dir:            dir,
		WorkspaceRoot:  resolvedWorkspaceRoot,
		Env:            sanitizedVerifyGitEnv(resolvedWorkspaceRoot),
		MaxOutputBytes: 16 << 20,
	})
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("git %s exited %d: %s", strings.Join(args, " "), res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return res.Stdout, nil
}

func walkContainedDirHandle(wsRoot *os.Root, relDir string) (*os.Root, os.FileInfo, error) {
	cleanRel := filepath.ToSlash(relDir)
	if cleanRel == "" || cleanRel == "." {
		st, err := wsRoot.Stat(".")
		if err != nil {
			return nil, nil, fmt.Errorf("%w: stat root: %v", safefs.ErrPathEscape, err)
		}
		return wsRoot, st, nil
	}
	parts := strings.Split(cleanRel, "/")
	curRoot := wsRoot
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." {
			if curRoot != wsRoot {
				_ = curRoot.Close()
			}
			return nil, nil, fmt.Errorf("%w: invalid path segment %q in %q", safefs.ErrPathEscape, seg, relDir)
		}
		if testHookDuringTreeDigestWalk != nil {
			testHookDuringTreeDigestWalk(cleanRel, seg)
		}
		preSt, lerr := curRoot.Lstat(seg)
		if lerr != nil {
			if curRoot != wsRoot {
				_ = curRoot.Close()
			}
			return nil, nil, fmt.Errorf("%w: lstat %s in %q: %v", safefs.ErrPathEscape, seg, relDir, lerr)
		}
		if !preSt.IsDir() || preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(preSt) {
			if curRoot != wsRoot {
				_ = curRoot.Close()
			}
			return nil, nil, fmt.Errorf("%w: ancestor %s in %q is not a regular directory", safefs.ErrPathEscape, seg, relDir)
		}
		nextRoot, oerr := curRoot.OpenRoot(seg)
		if oerr != nil {
			if curRoot != wsRoot {
				_ = curRoot.Close()
			}
			return nil, nil, fmt.Errorf("%w: open root %s in %q: %v", safefs.ErrPathEscape, seg, relDir, oerr)
		}
		dotStat, dotErr := nextRoot.Stat(".")
		postSt, postErr := curRoot.Lstat(seg)
		if dotErr != nil || postErr != nil ||
			!dotStat.IsDir() || !postSt.IsDir() ||
			postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(postSt) ||
			!os.SameFile(preSt, dotStat) || !os.SameFile(dotStat, postSt) {
			_ = nextRoot.Close()
			if curRoot != wsRoot {
				_ = curRoot.Close()
			}
			return nil, nil, fmt.Errorf("%w: directory identity mismatch on %s in %q", safefs.ErrPathEscape, seg, relDir)
		}
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
	}
	st, err := curRoot.Stat(".")
	if err != nil {
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		return nil, nil, fmt.Errorf("%w: stat %q: %v", safefs.ErrPathEscape, relDir, err)
	}
	return curRoot, st, nil
}

func readContainedWorktreeLeaf(wsRoot *os.Root, relPath string, maxBytes int64) ([]byte, bool, error) {
	cleanRel := filepath.ToSlash(relPath)
	if cleanRel == "" || cleanRel == "." || strings.HasPrefix(cleanRel, "/") || strings.ContainsRune(cleanRel, 0) {
		return nil, false, fmt.Errorf("%w: invalid worktree relative path %q", safefs.ErrPathEscape, relPath)
	}
	parts := strings.Split(cleanRel, "/")
	curRoot := wsRoot
	defer func() {
		if curRoot != nil && curRoot != wsRoot {
			_ = curRoot.Close()
		}
	}()
	for _, seg := range parts[:len(parts)-1] {
		if seg == "" || seg == "." || seg == ".." {
			return nil, false, fmt.Errorf("%w: invalid ancestor segment %q in %q", safefs.ErrPathEscape, seg, relPath)
		}
		if testHookDuringTreeDigestWalk != nil {
			testHookDuringTreeDigestWalk(cleanRel, seg)
		}
		preSt, lerr := curRoot.Lstat(seg)
		if lerr != nil {
			if errors.Is(lerr, fs.ErrNotExist) {
				return nil, false, nil
			}
			return nil, false, fmt.Errorf("%w: lstat %s in %q: %v", safefs.ErrPathEscape, seg, relPath, lerr)
		}
		if !preSt.IsDir() || preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(preSt) {
			return nil, false, fmt.Errorf("%w: ancestor %s in %q is not a regular directory", safefs.ErrPathEscape, seg, relPath)
		}
		nextRoot, oerr := curRoot.OpenRoot(seg)
		if oerr != nil {
			return nil, false, fmt.Errorf("%w: open root %s in %q: %v", safefs.ErrPathEscape, seg, relPath, oerr)
		}
		dotStat, dotErr := nextRoot.Stat(".")
		postSt, postErr := curRoot.Lstat(seg)
		if dotErr != nil || postErr != nil ||
			!dotStat.IsDir() || !postSt.IsDir() ||
			postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(postSt) ||
			!os.SameFile(preSt, dotStat) || !os.SameFile(dotStat, postSt) {
			_ = nextRoot.Close()
			return nil, false, fmt.Errorf("%w: ancestor identity mismatch on %s in %q", safefs.ErrPathEscape, seg, relPath)
		}
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
	}

	leaf := parts[len(parts)-1]
	if leaf == "" || leaf == "." || leaf == ".." {
		return nil, false, fmt.Errorf("%w: invalid leaf segment %q", safefs.ErrPathEscape, relPath)
	}
	if testHookDuringTreeDigestWalk != nil {
		testHookDuringTreeDigestWalk(cleanRel, leaf)
	}
	fi, err := curRoot.Lstat(leaf)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%w: lstat leaf %q: %v", safefs.ErrPathEscape, relPath, err)
	}
	if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(fi) || !fi.Mode().IsRegular() {
		return nil, false, fmt.Errorf("%w: non-regular or symlinked worktree leaf %q", safefs.ErrPathEscape, relPath)
	}
	f, err := safefs.OpenContainedLeafReadOnly(curRoot, leaf)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%w: open leaf %q: %v", safefs.ErrPathEscape, relPath, err)
	}
	defer func() { _ = f.Close() }()
	fdStat, err := f.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("%w: stat open leaf %q: %v", safefs.ErrPathEscape, relPath, err)
	}
	if !fdStat.Mode().IsRegular() || fdStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(fdStat) || !os.SameFile(fi, fdStat) {
		return nil, false, fmt.Errorf("%w: leaf identity changed during open %q", safefs.ErrPathEscape, relPath)
	}
	if maxBytes <= 0 {
		maxBytes = 256 << 20
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("read %q: %w", relPath, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, false, fmt.Errorf("file %q exceeds max size %d", relPath, maxBytes)
	}
	postSt, err := curRoot.Lstat(leaf)
	if err != nil || !postSt.Mode().IsRegular() || postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(postSt) || !os.SameFile(fdStat, postSt) {
		return nil, false, fmt.Errorf("%w: leaf identity changed during read %q", safefs.ErrPathEscape, relPath)
	}
	return data, true, nil
}

func verifyContainedGitPathTarget(wsRoot *os.Root, resolvedWS, baseAbs, targetRaw string) error {
	target := strings.TrimSpace(targetRaw)
	if target == "" {
		return fmt.Errorf("%w: empty gitdir target", safefs.ErrPathEscape)
	}
	candidate := target
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(baseAbs, filepath.FromSlash(candidate))
	}
	resolvedTarget, err := safefs.ResolveContainedPath(resolvedWS, candidate)
	if err != nil {
		return fmt.Errorf("%w: gitdir target %q escapes workspace: %v", safefs.ErrPathEscape, targetRaw, err)
	}
	relTarget, err := filepath.Rel(resolvedWS, resolvedTarget)
	if err != nil || relTarget == ".." || strings.HasPrefix(relTarget, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: gitdir target %q escapes workspace", safefs.ErrPathEscape, targetRaw)
	}
	relSlash := filepath.ToSlash(relTarget)
	dirHandle, _, err := walkContainedDirHandle(wsRoot, relSlash)
	if err != nil {
		return err
	}
	if dirHandle != wsRoot {
		_ = dirHandle.Close()
	}
	commondirRel := relSlash + "/commondir"
	if commData, exists, err := readContainedWorktreeLeaf(wsRoot, commondirRel, 4096); err != nil {
		return err
	} else if exists {
		cdTarget := strings.TrimSpace(string(commData))
		if cdTarget != "" {
			cdCand := cdTarget
			if !filepath.IsAbs(cdCand) {
				cdCand = filepath.Join(resolvedTarget, filepath.FromSlash(cdCand))
			}
			cdResolved, rerr := safefs.ResolveContainedPath(resolvedWS, cdCand)
			if rerr != nil {
				return fmt.Errorf("%w: commondir target %q escapes workspace: %v", safefs.ErrPathEscape, cdTarget, rerr)
			}
			cdRel, relErr := filepath.Rel(resolvedWS, cdResolved)
			if relErr != nil || cdRel == ".." || strings.HasPrefix(cdRel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("%w: commondir target %q escapes workspace", safefs.ErrPathEscape, cdTarget)
			}
			cdHandle, _, werr := walkContainedDirHandle(wsRoot, filepath.ToSlash(cdRel))
			if werr != nil {
				return werr
			}
			if cdHandle != wsRoot {
				_ = cdHandle.Close()
			}
		}
	}
	return nil
}

func verifySubmoduleDotGit(wsRoot *os.Root, resolvedWS, subRel string) error {
	dotGitRel := subRel + "/.git"
	dotGitInfo, err := wsRoot.Lstat(dotGitRel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fs.ErrNotExist
		}
		return fmt.Errorf("%w: lstat %s: %v", safefs.ErrPathEscape, dotGitRel, err)
	}
	if dotGitInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(dotGitInfo) || (!dotGitInfo.IsDir() && !dotGitInfo.Mode().IsRegular()) {
		return fmt.Errorf("%w: unsafe submodule .git %q", safefs.ErrPathEscape, dotGitRel)
	}
	if dotGitInfo.IsDir() {
		h, _, werr := walkContainedDirHandle(wsRoot, dotGitRel)
		if werr != nil {
			return werr
		}
		if h != wsRoot {
			_ = h.Close()
		}
		commondirRel := dotGitRel + "/commondir"
		if commData, exists, cerr := readContainedWorktreeLeaf(wsRoot, commondirRel, 4096); cerr != nil {
			return cerr
		} else if exists {
			cdTarget := strings.TrimSpace(string(commData))
			if cdTarget != "" {
				dotGitAbs := filepath.Join(resolvedWS, filepath.FromSlash(dotGitRel))
				cdCand := cdTarget
				if !filepath.IsAbs(cdCand) {
					cdCand = filepath.Join(dotGitAbs, filepath.FromSlash(cdCand))
				}
				cdResolved, rerr := safefs.ResolveContainedPath(resolvedWS, cdCand)
				if rerr != nil {
					return fmt.Errorf("%w: submodule commondir %q escapes workspace: %v", safefs.ErrPathEscape, cdTarget, rerr)
				}
				cdRel, relErr := filepath.Rel(resolvedWS, cdResolved)
				if relErr != nil || cdRel == ".." || strings.HasPrefix(cdRel, ".."+string(filepath.Separator)) {
					return fmt.Errorf("%w: submodule commondir %q escapes workspace", safefs.ErrPathEscape, cdTarget)
				}
				cdHandle, _, dwerr := walkContainedDirHandle(wsRoot, filepath.ToSlash(cdRel))
				if dwerr != nil {
					return dwerr
				}
				if cdHandle != wsRoot {
					_ = cdHandle.Close()
				}
			}
		}
		return nil
	}
	raw, exists, rerr := readContainedWorktreeLeaf(wsRoot, dotGitRel, 4096)
	if rerr != nil {
		return rerr
	}
	if !exists {
		return fs.ErrNotExist
	}
	line := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(line, "gitdir:") {
		return fmt.Errorf("%w: invalid .git gitfile in %s", safefs.ErrPathEscape, subRel)
	}
	target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	subAbs := filepath.Join(resolvedWS, filepath.FromSlash(subRel))
	return verifyContainedGitPathTarget(wsRoot, resolvedWS, subAbs, target)
}

func checkHiddenWorktreeFlags(lsFilesVOut []byte, scope string) error {
	for _, rec := range bytes.Split(lsFilesVOut, []byte{0}) {
		if len(rec) < 3 || rec[1] != ' ' {
			continue
		}
		tag := rec[0]
		if (tag >= 'a' && tag <= 'z') || tag == 'S' {
			path := string(rec[2:])
			return fmt.Errorf("%w: hidden worktree index flag %q on %s in %s", ErrVerificationHiddenWorktreeFlags, string(tag), path, scope)
		}
	}
	return nil
}

func isValidHexSHA40or64(sha string) bool {
	if len(sha) != 40 && len(sha) != 64 {
		return false
	}
	_, err := hex.DecodeString(sha)
	return err == nil
}

func collectTreeDigestEntries(ctx context.Context, gitExe, resolvedWS string, wsRoot *os.Root, subRel string, depth int, entries *[]string) error {
	if depth > 8 {
		return fmt.Errorf("%w: submodule nesting exceeds maximum depth", safefs.ErrPathEscape)
	}
	repoDir := resolvedWS
	scopeLabel := "superproject"
	var subDirStat os.FileInfo
	if subRel != "" {
		scopeLabel = subRel
		repoDir = filepath.Join(resolvedWS, filepath.FromSlash(subRel))
		subHandle, st, err := walkContainedDirHandle(wsRoot, subRel)
		if err != nil {
			return err
		}
		if subHandle != wsRoot {
			_ = subHandle.Close()
		}
		subDirStat = st

		if err := verifySubmoduleDotGit(wsRoot, resolvedWS, subRel); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				*entries = append(*entries, "submodule:"+subRel+":uninitialized")
				return nil
			}
			return err
		}
	}

	verifyIdentity := func() error {
		if subRel == "" {
			return nil
		}
		osSt, err1 := os.Lstat(repoDir)
		rootSt, err2 := wsRoot.Lstat(subRel)
		if err1 != nil || err2 != nil ||
			osSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(osSt) ||
			rootSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(rootSt) ||
			!os.SameFile(subDirStat, osSt) || !os.SameFile(subDirStat, rootSt) {
			return fmt.Errorf("%w: submodule %q directory identity diverged", safefs.ErrPathEscape, subRel)
		}
		return nil
	}

	runSubGit := func(args ...string) ([]byte, error) {
		if subRel != "" && testHookBeforeSubmoduleGitCall != nil {
			testHookBeforeSubmoduleGitCall(subRel)
		}
		if err := verifyIdentity(); err != nil {
			return nil, err
		}
		out, err := runVerifyGit(ctx, gitExe, resolvedWS, repoDir, args...)
		if idErr := verifyIdentity(); idErr != nil {
			return nil, idErr
		}
		return out, err
	}

	if subRel != "" {
		topOut, err := runSubGit("rev-parse", "--show-toplevel")
		if err != nil {
			return fmt.Errorf("%w: submodule rev-parse --show-toplevel (%s): %v", safefs.ErrPathEscape, subRel, err)
		}
		topPath := strings.TrimSpace(string(topOut))
		topSt, lerr := os.Lstat(topPath)
		if lerr != nil || !os.SameFile(subDirStat, topSt) {
			return fmt.Errorf("%w: submodule %q rev-parse --show-toplevel (%q) does not match submodule directory", safefs.ErrPathEscape, subRel, topPath)
		}
		subHeadRaw, herr := runSubGit("rev-parse", "--verify", "HEAD")
		if herr != nil {
			return fmt.Errorf("%w: submodule %q has unreadable HEAD: %v", ErrVerificationDirtySubmoduleWorktree, subRel, herr)
		}
		subHead := strings.TrimSpace(string(subHeadRaw))
		if !isValidHexSHA40or64(subHead) {
			return fmt.Errorf("%w: submodule %q returned invalid HEAD %q", ErrVerificationDirtySubmoduleWorktree, subRel, subHead)
		}
		subStatus, serr := runSubGit("status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
		if serr != nil {
			return fmt.Errorf("%w: submodule %q status failed: %v", ErrVerificationDirtySubmoduleWorktree, subRel, serr)
		}
		if len(subStatus) > 0 {
			return fmt.Errorf("%w: submodule %q worktree is dirty", ErrVerificationDirtySubmoduleWorktree, subRel)
		}
		*entries = append(*entries, "submodule-head:"+subRel+":"+subHead)
	}

	lsVOut, err := runSubGit("ls-files", "-v", "-z")
	if err != nil {
		return fmt.Errorf("git ls-files -v (%s): %w", scopeLabel, err)
	}
	if err := checkHiddenWorktreeFlags(lsVOut, scopeLabel); err != nil {
		return err
	}

	stageOut, err := runSubGit("ls-files", "--stage", "-z")
	if err != nil {
		return fmt.Errorf("git ls-files --stage (%s): %w", scopeLabel, err)
	}

	seenWorktreePaths := make(map[string]bool)
	for _, rec := range bytes.Split(stageOut, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, entryRel, hasTab := strings.Cut(string(rec), "\t")
		if !hasTab {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) < 3 {
			continue
		}
		mode, objSHA := fields[0], fields[1]
		wsRel := entryRel
		if subRel != "" {
			wsRel = subRel + "/" + entryRel
		}
		if mode == "120000" {
			return fmt.Errorf("%w: tracked symlink 120000 %q refused", safefs.ErrPathEscape, wsRel)
		}
		if mode == "160000" {
			seenWorktreePaths[wsRel] = true
			*entries = append(*entries, "gitlink:"+wsRel+":"+objSHA)
			if err := collectTreeDigestEntries(ctx, gitExe, resolvedWS, wsRoot, wsRel, depth+1, entries); err != nil {
				return err
			}
			continue
		}
		seenWorktreePaths[wsRel] = true
		data, exists, rerr := readContainedWorktreeLeaf(wsRoot, wsRel, 256<<20)
		if rerr != nil {
			return rerr
		}
		if !exists {
			*entries = append(*entries, fmt.Sprintf("tracked:%s:%s:%s:deleted", wsRel, mode, objSHA))
			continue
		}
		fSum := sha256.Sum256(data)
		*entries = append(*entries, fmt.Sprintf("tracked:%s:%s:%s:%s", wsRel, mode, objSHA, hex.EncodeToString(fSum[:])))
	}

	if subRel == "" {
		statusOut, err := runSubGit("status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
		if err != nil {
			return fmt.Errorf("git status (%s): %w", scopeLabel, err)
		}
		for _, rec := range bytes.Split(statusOut, []byte{0}) {
			if len(rec) <= 3 || rec[2] != ' ' {
				continue
			}
			xy := string(rec[:2])
			rel := string(rec[3:])
			if seenWorktreePaths[rel] {
				continue
			}
			cleanStatusRel := strings.TrimSuffix(filepath.ToSlash(rel), "/")
			if cleanStatusRel != "" {
				if stInfo, stErr := wsRoot.Lstat(cleanStatusRel); stErr == nil && stInfo.IsDir() {
					if stInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(stInfo) {
						return fmt.Errorf("%w: status directory %q is a symlink or reparse point", safefs.ErrPathEscape, rel)
					}
					dh, _, dwErr := walkContainedDirHandle(wsRoot, cleanStatusRel)
					if dwErr != nil {
						return dwErr
					}
					if dh != wsRoot {
						_ = dh.Close()
					}
					*entries = append(*entries, fmt.Sprintf("status:%s:%s:dir", cleanStatusRel, xy))
					continue
				}
			}
			data, exists, rerr := readContainedWorktreeLeaf(wsRoot, rel, 256<<20)
			if rerr != nil {
				return rerr
			}
			if !exists {
				*entries = append(*entries, fmt.Sprintf("status:%s:%s:deleted", rel, xy))
				continue
			}
			fSum := sha256.Sum256(data)
			*entries = append(*entries, fmt.Sprintf("status:%s:%s:%s", rel, xy, hex.EncodeToString(fSum[:])))
		}
	}
	return nil
}

// ComputeWorkspaceTreeDigest computes the live HEAD SHA and a deterministic SHA-256 tree digest
// bound to HEAD, index stage entries, checked-out submodules, and on-disk regular worktree bytes.
func ComputeWorkspaceTreeDigest(ctx context.Context, workspaceRoot string) (string, string, error) {
	resolvedWS, err := safefs.ResolveContainedPath(workspaceRoot, ".")
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrVerificationWorkdirInvalid, err)
	}
	gitExe, err := exec.LookPath("git")
	if err != nil {
		return "", "", fmt.Errorf("resolve git executable: %w", err)
	}
	headOut, err := runVerifyGit(ctx, gitExe, resolvedWS, resolvedWS, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrVerificationHeadInvalid, err)
	}
	headSHA := strings.TrimSpace(string(headOut))
	if !isValidHexSHA40or64(headSHA) {
		return "", "", fmt.Errorf("%w: invalid HEAD SHA %q", ErrVerificationHeadInvalid, headSHA)
	}

	wsRoot, err := os.OpenRoot(resolvedWS)
	if err != nil {
		return "", "", fmt.Errorf("%w: open workspace root: %v", safefs.ErrPathEscape, err)
	}
	defer func() { _ = wsRoot.Close() }()

	entries := []string{"head:" + headSHA}
	if err := collectTreeDigestEntries(ctx, gitExe, resolvedWS, wsRoot, "", 0, &entries); err != nil {
		return "", "", err
	}
	sort.Strings(entries)
	h := sha256.New()
	for _, entry := range entries {
		_, _ = h.Write([]byte(entry))
		_, _ = h.Write([]byte{0})
	}
	return headSHA, hex.EncodeToString(h.Sum(nil)), nil
}

var (
	verifyZeroTestsRe     = regexp.MustCompile(`(?i)\b(?:0\s+(?:tests?\s+(?:executed|run|passed)|(?:passed|executed)\b)|ran\s+0\s+tests?\b)`)
	verifyPositiveTestsRe = regexp.MustCompile(`(?i)\b(?:[1-9]\d*\s+(?:tests?\s+)?(?:passed|passing|executed|run)|ran\s+[1-9]\d*\s+tests?)\b`)
)

// ValidateNonVacuousTestRun validates that a successful test command executed at least one test.
func ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error {
	if exitCode != 0 {
		return nil
	}
	combined := string(stdout) + "\n" + string(stderr)
	vacuous, executed := false, false
	for _, rawLine := range strings.Split(combined, "\n") {
		s := strings.TrimSpace(rawLine)
		lower := strings.ToLower(s)
		if strings.Contains(lower, "[no tests to run]") ||
			strings.Contains(lower, "testing: warning: no tests to run") ||
			verifyZeroTestsRe.MatchString(s) ||
			(strings.HasPrefix(s, "?") && strings.Contains(lower, "[no test files]")) {
			vacuous = true
		}
		if (strings.HasPrefix(s, "ok ") || strings.HasPrefix(s, "ok\t")) && !strings.Contains(lower, "[no tests to run]") {
			executed = true
		}
		if strings.HasPrefix(s, "=== RUN ") || strings.HasPrefix(s, "--- PASS:") || verifyPositiveTestsRe.MatchString(s) {
			executed = true
		}
		if strings.HasPrefix(s, "{") {
			var ev struct {
				Action string
				Test   string
				Output string
			}
			if json.Unmarshal([]byte(s), &ev) == nil {
				if ev.Test != "" && ev.Action == "run" {
					executed = true
				}
				if verifyPositiveTestsRe.MatchString(ev.Output) {
					executed = true
				}
				outLow := strings.ToLower(ev.Output)
				if strings.Contains(outLow, "[no tests to run]") ||
					strings.Contains(outLow, "testing: warning: no tests to run") ||
					strings.Contains(outLow, "[no test files]") ||
					verifyZeroTestsRe.MatchString(outLow) {
					vacuous = true
				}
			}
		}
	}
	if vacuous && !executed {
		return fmt.Errorf("%w: no tests executed", ErrVacuousTestRunRefused)
	}
	return nil
}

func validateNonVacuousVerificationOutput(stdout, stderr []byte, exitCode int) error {
	if err := ValidateNonVacuousTestRun(stdout, stderr, exitCode); err != nil {
		return fmt.Errorf("%w: %w", ErrVerificationCommandVacuous, err)
	}
	if exitCode != 0 {
		return nil
	}
	combined := string(stdout) + "\n" + string(stderr)
	if strings.TrimSpace(combined) == "" {
		return fmt.Errorf("%w: verification command produced empty output", ErrVerificationCommandVacuous)
	}
	return nil
}

// ExtractPanicAndStackTrace inspects stdout and stderr for Go/runtime panic headers
// and stack traces, returning full stack trace fidelity even when logs are truncated.
func ExtractPanicAndStackTrace(stdout, stderr []byte) (bool, string, string) {
	combined := string(stderr)
	if strings.TrimSpace(string(stdout)) != "" {
		if combined != "" {
			combined += "\n"
		}
		combined += string(stdout)
	}
	lines := strings.Split(strings.ReplaceAll(combined, "\r\n", "\n"), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		isGoPanic := strings.HasPrefix(trimmed, "panic:") || strings.HasPrefix(trimmed, "fatal error:")
		isTraceback := strings.HasPrefix(trimmed, "Traceback (most recent call last):")
		if !isGoPanic && !isTraceback {
			continue
		}
		var trace []string
		for j := i; j < len(lines); j++ {
			t := lines[j]
			if j > i && strings.HasPrefix(t, "FAIL\t") {
				break
			}
			if j > i && strings.TrimSpace(t) == "" && j+1 < len(lines) && !strings.HasPrefix(lines[j+1], "goroutine ") && !strings.HasPrefix(lines[j+1], "\t") && !strings.HasPrefix(lines[j+1], "  ") {
				break
			}
			trace = append(trace, t)
		}
		return true, trimmed, strings.TrimSpace(strings.Join(trace, "\n"))
	}
	return false, "", ""
}

func truncateReceiptLog(raw []byte, maxBytes int) (string, bool) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxReceiptLogBytes
	}
	if len(raw) <= maxBytes {
		return string(raw), false
	}
	return string(raw[:maxBytes]), true
}

func computeReceiptDigest(r VerificationReceipt) string {
	r.ReceiptSHA256 = ""
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func resolveAllowedExecPath(spec VerificationSpec, resolvedDir string) (string, error) {
	if len(spec.Argv) == 0 || spec.Argv[0] == "" {
		return "", errors.New("verifyrunner: empty argv")
	}
	exe := spec.Argv[0]
	allowed := false
	for _, a := range spec.Allowlist {
		if a == exe {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("%w: %q", procexec.ErrExecNotAllowed, exe)
	}
	if procexec.IsShell(exe) {
		return "", fmt.Errorf("%w: %q", procexec.ErrExecShellForbidden, exe)
	}
	if low := strings.ToLower(exe); strings.HasSuffix(low, ".bat") || strings.HasSuffix(low, ".cmd") {
		return "", fmt.Errorf("%w: batch script %q", procexec.ErrExecShellForbidden, exe)
	}
	execPath := exe
	if !strings.ContainsAny(exe, `/\`) {
		p, lerr := exec.LookPath(exe)
		switch {
		case errors.Is(lerr, exec.ErrDot), lerr == nil && !filepath.IsAbs(p):
			return "", fmt.Errorf("%w: relative PATH resolution for %q", procexec.ErrExecNotAllowed, exe)
		case lerr == nil:
			execPath = p
		default:
			return "", fmt.Errorf("resolve executable %q: %w", exe, lerr)
		}
	}
	if err := procexec.RejectScriptExecutable(execPath, resolvedDir); err != nil {
		return "", err
	}
	return execPath, nil
}

// EnsureContainedParentDirs creates relParent segment-by-segment under wsAbs using
// handle-confined os.Root traversal with symlink, irregular-file, reparse-point, and SameFile checks.
func EnsureContainedParentDirs(wsAbs, relParent string) error {
	if relParent == "" || relParent == "." {
		return nil
	}
	wsRoot, rerr := os.OpenRoot(wsAbs)
	if rerr != nil {
		return fmt.Errorf("%w: open workspace root: %v", safefs.ErrPathEscape, rerr)
	}
	defer func() { _ = wsRoot.Close() }()
	curRoot := wsRoot
	defer func() {
		if curRoot != nil && curRoot != wsRoot {
			_ = curRoot.Close()
		}
	}()
	for _, seg := range strings.Split(filepath.ToSlash(relParent), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: invalid parent segment %q", safefs.ErrPathEscape, seg)
		}
		if mkErr := curRoot.Mkdir(seg, 0o755); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
			return fmt.Errorf("%w: mkdir %s: %v", safefs.ErrPathEscape, seg, mkErr)
		}
		preSt, lerr := curRoot.Lstat(seg)
		if lerr != nil {
			return fmt.Errorf("%w: lstat %s: %v", safefs.ErrPathEscape, seg, lerr)
		}
		if !preSt.IsDir() || preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(preSt) {
			return fmt.Errorf("%w: unsafe ancestor %q", safefs.ErrPathEscape, seg)
		}
		nextRoot, oerr := curRoot.OpenRoot(seg)
		if oerr != nil {
			return fmt.Errorf("%w: open root %s: %v", safefs.ErrPathEscape, seg, oerr)
		}
		dotSt, derr := nextRoot.Stat(".")
		postSt, perr := curRoot.Lstat(seg)
		if derr != nil || perr != nil || !dotSt.IsDir() || !postSt.IsDir() ||
			postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isWindowsReparsePointFunc(postSt) ||
			!os.SameFile(preSt, dotSt) || !os.SameFile(dotSt, postSt) {
			_ = nextRoot.Close()
			return fmt.Errorf("%w: ancestor identity mismatch on %s", safefs.ErrPathEscape, seg)
		}
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
	}
	return nil
}

func persistVerificationReceipt(ctx context.Context, resolvedWS, relPath string, receipt VerificationReceipt) error {
	resolvedDst, err := safefs.ResolveContainedPath(resolvedWS, relPath)
	if err != nil {
		return err
	}
	relFromWS, err := filepath.Rel(resolvedWS, resolvedDst)
	if err != nil || relFromWS == "." || relFromWS == ".." || strings.HasPrefix(relFromWS, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %q", safefs.ErrPathEscape, relPath)
	}
	relParent := filepath.ToSlash(filepath.Dir(relFromWS))
	if err := EnsureContainedParentDirs(resolvedWS, relParent); err != nil {
		return err
	}
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = safefs.CASWriteWithBackoff(ctx, resolvedWS, filepath.ToSlash(relFromWS), safefs.CASBackoffConfig{}, func(safefs.FilePreState) ([]byte, error) {
		return data, nil
	})
	return err
}

// RunVerificationCommand validates spec, binds live HeadSHA and TreeDigest before launch,
// supervises execution through the platform-specific kernel descendant supervisor, refuses
// vacuous runs, captures panics/stack traces with full fidelity, and optionally persists the receipt.
func RunVerificationCommand(ctx context.Context, spec VerificationSpec) (VerificationReceipt, error) {
	receipt := VerificationReceipt{
		SchemaVersion: VerificationReceiptSchemaVersion,
		CommandID:     strings.TrimSpace(spec.CommandID),
	}
	if receipt.CommandID == "" {
		receipt.FailureReason = "command_id is required"
		return receipt, errors.New("verifyrunner: command_id is required")
	}
	resolvedWS, err := safefs.ResolveContainedPath(spec.WorkspaceRoot, ".")
	if err != nil {
		receipt.FailureReason = err.Error()
		return receipt, fmt.Errorf("%w: %v", ErrVerificationWorkdirInvalid, err)
	}
	dir := spec.WorkingDir
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	resolvedDir, err := procexec.ValidateWorkingDir(dir, resolvedWS)
	if err != nil {
		receipt.FailureReason = err.Error()
		return receipt, fmt.Errorf("%w: %v", ErrVerificationWorkdirInvalid, err)
	}
	execPath, err := resolveAllowedExecPath(spec, resolvedDir)
	if err != nil {
		receipt.FailureReason = err.Error()
		return receipt, err
	}

	actualHeadSHA, actualTreeDigest, err := ComputeWorkspaceTreeDigest(ctx, resolvedWS)
	if err != nil {
		receipt.FailureReason = err.Error()
		return receipt, err
	}
	receipt.HeadSHA = actualHeadSHA
	receipt.TreeDigest = actualTreeDigest

	if strings.TrimSpace(spec.HeadSHA) != "" && !strings.EqualFold(strings.TrimSpace(spec.HeadSHA), actualHeadSHA) {
		merr := fmt.Errorf("%w: expected head_sha %s, live %s", ErrVerificationTreeStateMismatch, spec.HeadSHA, actualHeadSHA)
		receipt.FailureReason = merr.Error()
		receipt.ReceiptSHA256 = computeReceiptDigest(receipt)
		return receipt, merr
	}
	if strings.TrimSpace(spec.TreeDigest) != "" && !strings.EqualFold(strings.TrimSpace(spec.TreeDigest), actualTreeDigest) {
		merr := fmt.Errorf("%w: expected tree_digest %s, live %s", ErrVerificationTreeStateMismatch, spec.TreeDigest, actualTreeDigest)
		receipt.FailureReason = merr.Error()
		receipt.ReceiptSHA256 = computeReceiptDigest(receipt)
		return receipt, merr
	}

	if err := ctx.Err(); err != nil {
		receipt.FailureReason = err.Error()
		return receipt, err
	}

	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = 300 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resolvedArgv := append([]string{execPath}, spec.Argv[1:]...)
	start := time.Now()
	res, runErr := runPlatformSupervisedFixedArgv(runCtx, spec, resolvedDir, resolvedArgv)
	receipt.DurationMs = time.Since(start).Milliseconds()
	receipt.ExitCode = res.ExitCode

	panicDetected, panicSummary, stackTrace := ExtractPanicAndStackTrace(res.Stdout, res.Stderr)
	receipt.PanicDetected = panicDetected
	receipt.PanicSummary = panicSummary
	receipt.StackTrace = stackTrace

	receipt.StdoutLog, receipt.StdoutTruncated = truncateReceiptLog(res.Stdout, spec.MaxReceiptLogBytes)
	receipt.StderrLog, receipt.StderrTruncated = truncateReceiptLog(res.Stderr, spec.MaxReceiptLogBytes)

	if runErr != nil {
		receipt.Passed = false
		if receipt.ExitCode == 0 {
			receipt.ExitCode = 1
		}
		receipt.FailureReason = runErr.Error()
		receipt.ReceiptSHA256 = computeReceiptDigest(receipt)
		if spec.ReceiptRelPath != "" {
			// Best-effort receipt persistence on pre-existing run failure; original runErr takes precedence.
			_ = persistVerificationReceipt(ctx, resolvedWS, spec.ReceiptRelPath, receipt)
		}
		return receipt, runErr
	}

	if spec.RequireNonVacuous {
		if verr := validateNonVacuousVerificationOutput(res.Stdout, res.Stderr, res.ExitCode); verr != nil {
			receipt.Passed = false
			receipt.VacuousRefused = true
			receipt.ExitCode = 1
			receipt.FailureReason = verr.Error()
			receipt.ReceiptSHA256 = computeReceiptDigest(receipt)
			if spec.ReceiptRelPath != "" {
				// Best-effort receipt persistence on vacuous refusal; original verr takes precedence.
				_ = persistVerificationReceipt(ctx, resolvedWS, spec.ReceiptRelPath, receipt)
			}
			return receipt, verr
		}
	}

	receipt.Passed = res.ExitCode == 0 && !panicDetected
	if !receipt.Passed {
		if panicDetected {
			receipt.FailureReason = "panic detected: " + panicSummary
		} else {
			receipt.FailureReason = fmt.Sprintf("command %s exited %d", receipt.CommandID, res.ExitCode)
		}
	}
	receipt.ReceiptSHA256 = computeReceiptDigest(receipt)
	if spec.ReceiptRelPath != "" {
		if perr := persistVerificationReceipt(ctx, resolvedWS, spec.ReceiptRelPath, receipt); perr != nil {
			return receipt, perr
		}
	}
	return receipt, nil
}

// supervisedBoundedBuffer helper unused sentinel check to guarantee atomic import usage in portable file.
var _ = atomic.Bool{}
