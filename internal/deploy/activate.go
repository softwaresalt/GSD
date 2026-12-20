package deploy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// ActivationLockFilename is the filename for the exclusive workspace runtime activation lock under .gsd/.
const ActivationLockFilename = ".runtime-activate.lock"

// ActivationIntentSchemaVersion is the schema version for .gsd/activation-intent.json.
const ActivationIntentSchemaVersion = "1.0.0"

// ErrActivationLocked reports that another install/update operation holds .runtime-activate.lock.
var ErrActivationLocked = errors.New("workspace runtime activation lock is already held by another operation")

var activationPathSequence atomic.Uint64
var activateSidecarRenameFile = safefs.RenameFileReplaceAtomic
var activateSidecarRemoveFile = safefs.RemoveFileVacatePath
var activateSidecarSyncDir = safefs.SyncDirectoryDurable

var activationWindowsBackoffs = []time.Duration{
	5 * time.Millisecond,
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
	150 * time.Millisecond,
	250 * time.Millisecond,
	400 * time.Millisecond,
	600 * time.Millisecond,
}

// ActivationIntent is the durable activation journal written to <gsdDir>/activation-intent.json before binary/manifest swap.
type ActivationIntent struct {
	SchemaVersion         string           `json:"schema_version"`
	OpID                  string           `json:"op_id"`
	Phase                 string           `json:"phase"`
	PreviousVersion       string           `json:"previous_version,omitempty"`
	TargetVersion         string           `json:"target_version"`
	PrevExeBackupPath     string           `json:"prev_exe_backup_path,omitempty"`
	PriorBundleBackupPath string           `json:"prior_bundle_backup_path,omitempty"`
	CreatedTargetBundle   bool             `json:"created_target_bundle,omitempty"`
	StagedExePath         string           `json:"staged_exe_path"`
	TargetBundlePath      string           `json:"target_bundle_path"`
	TargetBundleSHA256    string           `json:"target_bundle_sha256"`
	TargetExeSHA256       string           `json:"target_exe_sha256"`
	PriorManifest         *RuntimeManifest `json:"prior_manifest,omitempty"`
	StartedAtUTC          string           `json:"started_at_utc"`
}

// StagedArtifacts holds verified staged files ready for transactional activation into <gsdDir>.
type StagedArtifacts struct {
	OpID               string
	TargetVersion      string
	StagedZipPath      string
	StagedExePath      string
	TargetBundleSHA256 string
	TargetExeSHA256    string
	PriorManifest      *RuntimeManifest
	Force              bool
}

// AcquireRuntimeActivationLock acquires an exclusive OS-level lock on <gsdDir>/.runtime-activate.lock.
func AcquireRuntimeActivationLock(gsdDir string) (func(), error) {
	if info, lErr := os.Lstat(gsdDir); lErr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(gsdDir) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return nil, fmt.Errorf("%w: %s is a symlink, reparse point, or non-directory", safefs.ErrPathEscape, gsdDir)
		}
	} else if !errors.Is(lErr, fs.ErrNotExist) {
		return nil, lErr
	}
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		return nil, err
	}
	info, err := os.Lstat(gsdDir)
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(gsdDir) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%w: %s is not a safe directory", safefs.ErrPathEscape, gsdDir)
	}
	lockAbs := filepath.Join(gsdDir, ActivationLockFilename)
	return acquireOSActivationLock(lockAbs)
}

// ActivateSidecarBinaryLocked atomically replaces a sidecar binary while the runtime activation lock is held.
// A true result reports that the replacement succeeded but Windows could not remove the backup.
func ActivateSidecarBinaryLocked(binDir, binaryName, stagedExePath string) (replacedWhileInUse bool, err error) {
	binDir, err = filepath.Abs(binDir)
	if err != nil {
		return false, err
	}
	binInfo, err := os.Lstat(binDir)
	if err != nil {
		return false, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(binDir) || binInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !binInfo.IsDir() {
		return false, fmt.Errorf("%w: sidecar binary directory %s is not a safe directory", safefs.ErrPathEscape, binDir)
	}
	if !isCleanSingleName(binaryName) {
		return false, fmt.Errorf("%w: unsafe sidecar binary name %q", safefs.ErrPathEscape, binaryName)
	}
	exeName := binaryName
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(exeName), ".exe") {
		exeName += ".exe"
	}
	target, err := safefs.ResolveContainedPath(binDir, exeName)
	if err != nil {
		return false, err
	}
	stagedAbs, err := filepath.Abs(stagedExePath)
	if err != nil {
		return false, err
	}
	relStage, err := filepath.Rel(binDir, stagedAbs)
	if err != nil || relStage == "." || relStage == ".." || strings.HasPrefix(relStage, ".."+string(filepath.Separator)) {
		return false, fmt.Errorf("%w: staged sidecar %s escapes %s", safefs.ErrPathEscape, stagedAbs, binDir)
	}
	stagedAbs, err = safefs.ResolveContainedPath(binDir, relStage)
	if err != nil {
		return false, err
	}
	stagedInfo, err := os.Lstat(stagedAbs)
	if err != nil {
		return false, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(stagedAbs) || stagedInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !stagedInfo.Mode().IsRegular() {
		return false, fmt.Errorf("%w: staged sidecar %s is not a regular non-linked file", safefs.ErrPathEscape, stagedAbs)
	}
	if err := syncFileContents(stagedAbs); err != nil {
		return false, fmt.Errorf("sync staged sidecar %s: %w", stagedAbs, err)
	}

	targetInfo, statErr := os.Lstat(target)
	if errors.Is(statErr, fs.ErrNotExist) {
		if err := activateSidecarRenameFile(stagedAbs, target); err != nil {
			return false, fmt.Errorf("activate staged sidecar %s -> %s: %w", stagedAbs, target, err)
		}
		if err := activateSidecarSyncDir(binDir); err != nil {
			return false, errors.Join(err, activateSidecarRemoveFile(target))
		}
		return false, nil
	}
	if statErr != nil {
		return false, statErr
	}
	if backlogroot.IsSymlinkOrReparsePoint(target) || targetInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !targetInfo.Mode().IsRegular() {
		return false, fmt.Errorf("%w: sidecar target %s is not a regular non-linked file", safefs.ErrPathEscape, target)
	}

	oldTarget := target + ".old"
	if oldInfo, oldErr := os.Lstat(oldTarget); oldErr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(oldTarget) || oldInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !oldInfo.Mode().IsRegular() {
			return false, fmt.Errorf("%w: stale sidecar backup %s is not a regular non-linked file", safefs.ErrPathEscape, oldTarget)
		}
		if err := activateSidecarRemoveFile(oldTarget); err != nil {
			return false, fmt.Errorf("remove stale sidecar backup %s: %w", oldTarget, err)
		}
	} else if !errors.Is(oldErr, fs.ErrNotExist) {
		return false, oldErr
	}
	if err := activateSidecarRenameFile(target, oldTarget); err != nil {
		return false, fmt.Errorf("move existing sidecar %s -> %s: %w", target, oldTarget, err)
	}
	rollback := func(cause error) error {
		if err := activateSidecarRenameFile(oldTarget, target); err != nil {
			return errors.Join(cause, fmt.Errorf("rollback sidecar %s -> %s: %w", oldTarget, target, err))
		}
		return errors.Join(cause, activateSidecarSyncDir(binDir))
	}
	if err := activateSidecarRenameFile(stagedAbs, target); err != nil {
		return false, rollback(fmt.Errorf("activate staged sidecar %s -> %s: %w", stagedAbs, target, err))
	}
	if err := activateSidecarSyncDir(binDir); err != nil {
		return false, rollback(err)
	}
	if err := activateSidecarRemoveFile(oldTarget); err != nil {
		if runtime.GOOS == "windows" {
			return true, nil
		}
		return false, rollback(fmt.Errorf("remove replaced sidecar backup %s: %w", oldTarget, err))
	}
	// Activation is durable; a backup that reappears after a crash is cleaned
	// up by the next activation and does not invalidate this replacement.
	return false, nil
}

func resolveContainedBackupPath(gsdDir, candidate string) (string, error) {
	c := strings.TrimSpace(candidate)
	if c == "" {
		return "", nil
	}
	gsdAbs, err := filepath.Abs(gsdDir)
	if err != nil {
		return "", err
	}
	var abs string
	if filepath.IsAbs(c) {
		abs = filepath.Clean(c)
	} else {
		if !isCleanSingleName(c) {
			return "", fmt.Errorf("%w: unsafe backup path %q", safefs.ErrPathEscape, candidate)
		}
		abs = filepath.Join(gsdAbs, c)
	}
	rel, rErr := filepath.Rel(gsdAbs, abs)
	if rErr != nil || !isCleanSingleName(rel) {
		return "", fmt.Errorf("%w: backup path %q escapes %s", safefs.ErrPathEscape, candidate, gsdAbs)
	}
	exists, lErr := lstatRegularActivationPath(abs)
	if lErr != nil {
		return "", lErr
	}
	if !exists {
		return abs, nil
	}
	return abs, nil
}

func validateActivationIntent(gsdDir string, intent ActivationIntent) (prevExeBakAbs string, priorBundleBakAbs string, err error) {
	if intent.SchemaVersion != ActivationIntentSchemaVersion {
		return "", "", fmt.Errorf("unsupported activation-intent schema_version %q", intent.SchemaVersion)
	}
	if strings.TrimSpace(intent.OpID) == "" || !bundle.IsValidSemver(intent.TargetVersion) {
		return "", "", fmt.Errorf("invalid op_id or target_version in activation-intent.json")
	}
	if intent.PreviousVersion != "" && !bundle.IsValidSemver(intent.PreviousVersion) {
		return "", "", fmt.Errorf("invalid previous_version in activation-intent.json")
	}
	if intent.TargetBundlePath != "" {
		if !isCleanSingleName(intent.TargetBundlePath) || intent.TargetBundlePath != bundle.VersionedBundleFilename(intent.TargetVersion) {
			return "", "", fmt.Errorf("invalid target_bundle_path %q in activation-intent.json", intent.TargetBundlePath)
		}
	}
	if intent.TargetBundleSHA256 != "" && !isValidSHA256Hex(intent.TargetBundleSHA256) {
		return "", "", fmt.Errorf("invalid target_bundle_sha256 in activation-intent.json")
	}
	if intent.TargetExeSHA256 != "" && !isValidSHA256Hex(intent.TargetExeSHA256) {
		return "", "", fmt.Errorf("invalid target_exe_sha256 in activation-intent.json")
	}
	if intent.PriorManifest != nil {
		if err := ValidateRuntimeManifest(*intent.PriorManifest); err != nil {
			return "", "", err
		}
	}
	if intent.PrevExeBackupPath != "" {
		prevExeBakAbs, err = resolveContainedBackupPath(gsdDir, intent.PrevExeBackupPath)
		if err != nil {
			return "", "", err
		}
		base := strings.ToLower(filepath.Base(prevExeBakAbs))
		exeBase := strings.ToLower(platformExecutableName())
		if !strings.HasPrefix(base, exeBase+".") || !strings.HasSuffix(base, ".bak") {
			return "", "", fmt.Errorf("%w: invalid executable backup basename %q", safefs.ErrPathEscape, filepath.Base(prevExeBakAbs))
		}
	}
	if intent.PriorBundleBackupPath != "" {
		priorBundleBakAbs, err = resolveContainedBackupPath(gsdDir, intent.PriorBundleBackupPath)
		if err != nil {
			return "", "", err
		}
		base := strings.ToLower(filepath.Base(priorBundleBakAbs))
		if !strings.HasPrefix(base, "gsd-assets-v") || !strings.HasSuffix(base, ".zip.prev.bak") {
			return "", "", fmt.Errorf("%w: invalid bundle backup basename %q", safefs.ErrPathEscape, filepath.Base(priorBundleBakAbs))
		}
	}
	return prevExeBakAbs, priorBundleBakAbs, nil
}

// SweepStaleExecutableBackups removes unlocked .gsd/gsd*.bak files left from prior in-use replacements,
// skipping all sweep deletions whenever an uncommitted activation-intent.json is present.
func SweepStaleExecutableBackups(gsdDir string) {
	if _, err := os.Lstat(filepath.Join(gsdDir, bundle.ActivationIntentFilename)); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return
	}
	entries, err := os.ReadDir(gsdDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if (strings.HasPrefix(lower, "gsd") && strings.HasSuffix(lower, ".bak")) ||
			(strings.Contains(lower, ".gsd-del-") && strings.HasSuffix(lower, ".tmp")) ||
			(strings.Contains(lower, ".gsd-old-") && strings.HasSuffix(lower, ".tmp")) {
			_ = safefs.RemoveFileVacatePath(filepath.Join(gsdDir, name))
		}
	}
}

func isIntentCommittedOnDisk(gsdDir string, intent ActivationIntent, curRM *RuntimeManifest) bool {
	if curRM == nil {
		return false
	}
	targetVer := bundle.NormalizeSemver(intent.TargetVersion)
	if bundle.NormalizeSemver(curRM.ActiveVersion) != targetVer {
		return false
	}
	if intent.OpID != "" && curRM.LastOpID != intent.OpID {
		return false
	}
	if intent.TargetExeSHA256 != "" && !strings.EqualFold(curRM.ExecutableSHA256, intent.TargetExeSHA256) {
		return false
	}
	if intent.TargetBundleSHA256 != "" && !strings.EqualFold(curRM.BundleSHA256, intent.TargetBundleSHA256) {
		return false
	}
	targetExe := filepath.Join(gsdDir, platformExecutableName())
	if intent.TargetExeSHA256 != "" {
		if gotExeSHA, err := sha256FileHex(targetExe); err != nil || !strings.EqualFold(gotExeSHA, intent.TargetExeSHA256) {
			return false
		}
	}
	verZipPath := filepath.Join(gsdDir, bundle.VersionedBundleFilename(targetVer))
	if intent.TargetBundleSHA256 != "" {
		if gotZipSHA, err := sha256FileHex(verZipPath); err != nil || !strings.EqualFold(gotZipSHA, intent.TargetBundleSHA256) {
			return false
		}
	}
	return true
}

func removeOrQuarantineExecutable(gsdDir, targetExe string) error {
	info, err := os.Lstat(targetExe)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%w: executable %s is not a regular file", safefs.ErrPathEscape, targetExe)
	}
	seq := activationPathSequence.Add(1)
	quarantine := filepath.Join(gsdDir, fmt.Sprintf("%s.uncommitted.%d-%d.bak", filepath.Base(targetExe), time.Now().UnixNano(), seq))
	if err := safefs.RenameFileReplaceAtomic(targetExe, quarantine); err != nil {
		return err
	}
	if err := safefs.RemoveFileVacatePath(quarantine); err != nil {
		return fmt.Errorf("remove quarantined executable %s: %w", quarantine, err)
	}
	return nil
}

func rollbackActivationBundle(verZipDst, priorBundleBakAbs string, createdTargetBundle bool) error {
	if priorBundleBakAbs != "" {
		if err := safefs.RemoveFileVacatePath(verZipDst); err != nil {
			return fmt.Errorf("vacate target bundle %s for rollback: %w", verZipDst, err)
		}
		if err := safefs.RenameFileReplaceAtomic(priorBundleBakAbs, verZipDst); err != nil {
			return fmt.Errorf("restore prior bundle %s -> %s: %w", priorBundleBakAbs, verZipDst, err)
		}
		return nil
	}
	if createdTargetBundle {
		if err := safefs.RemoveFileVacatePath(verZipDst); err != nil {
			return fmt.Errorf("remove newly created bundle %s during rollback: %w", verZipDst, err)
		}
	}
	return nil
}

func syncFileContents(path string) error {
	flags := os.O_RDWR
	if runtime.GOOS == "linux" {
		// Linux can fsync a read-only fd even while the verified image is mapped.
		flags = os.O_RDONLY
	}
	for attempt := 0; ; attempt++ {
		info, statErr := lstatActivationPathWithWindowsRetry(path)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("%w: staged executable %s is not a regular file", safefs.ErrPathEscape, path)
		}
		f, err := os.OpenFile(path, flags, 0)
		if err == nil {
			sErr := f.Sync()
			cErr := f.Close()
			if sErr != nil {
				return sErr
			}
			return cErr
		}
		var errno syscall.Errno
		if info.Mode().Perm()&0o200 == 0 || runtime.GOOS != "windows" ||
			!errors.As(err, &errno) || (errno != 5 && errno != 32 && errno != 33) ||
			attempt >= len(activationWindowsBackoffs) {
			return err
		}
		time.Sleep(activationWindowsBackoffs[attempt])
	}
}

func lstatActivationPathWithWindowsRetry(path string) (fs.FileInfo, error) {
	for attempt := 0; ; attempt++ {
		info, err := os.Lstat(path)
		var errno syscall.Errno
		if err == nil || errors.Is(err, fs.ErrNotExist) || runtime.GOOS != "windows" ||
			!errors.As(err, &errno) || (errno != 5 && errno != 32 && errno != 33) ||
			attempt >= len(activationWindowsBackoffs) {
			return info, err
		}
		time.Sleep(activationWindowsBackoffs[attempt])
	}
}

func lstatRegularActivationPath(path string) (bool, error) {
	info, err := lstatActivationPathWithWindowsRetry(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false, fmt.Errorf("%w: %s is not a regular file", safefs.ErrPathEscape, path)
	}
	return true, nil
}

func activationSiblingTempPath(path, marker string) (string, error) {
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if strings.TrimSpace(path) == "" || clean == "." || clean == ".." ||
		base == "." || base == ".." || base == string(filepath.Separator) ||
		strings.ContainsAny(base, `/\:`) {
		return "", fmt.Errorf("%w: unsafe activation temporary path %q", safefs.ErrPathEscape, path)
	}
	seq := activationPathSequence.Add(1)
	return filepath.Join(filepath.Dir(clean), fmt.Sprintf(".%s.%s-%d-%d-%d.tmp",
		base, marker, os.Getpid(), time.Now().UnixNano(), seq)), nil
}

func ensureSafeStagingRoot(gsdDir string) (string, error) {
	if info, lErr := os.Lstat(gsdDir); lErr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(gsdDir) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: %s is not a safe directory", safefs.ErrPathEscape, gsdDir)
		}
	} else if !errors.Is(lErr, fs.ErrNotExist) {
		return "", lErr
	}
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		return "", err
	}
	gsdReal, err := filepath.EvalSymlinks(gsdDir)
	if err != nil {
		return "", err
	}
	stagingRoot := filepath.Join(gsdDir, "staging")
	if info, lErr := os.Lstat(stagingRoot); lErr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(stagingRoot) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: %s is a symlink, reparse point, or non-directory", safefs.ErrPathEscape, stagingRoot)
		}
	}
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return "", err
	}
	stagingReal, err := filepath.EvalSymlinks(stagingRoot)
	if err != nil {
		return "", err
	}
	rel, rErr := filepath.Rel(gsdReal, stagingReal)
	if rErr != nil || rel != "staging" {
		return "", fmt.Errorf("%w: staging root %s escapes %s", safefs.ErrPathEscape, stagingReal, gsdReal)
	}
	return stagingRoot, nil
}

func cleanOrphanStagingDirs(gsdDir, preserveDir string) error {
	stagingRoot, err := ensureSafeStagingRoot(gsdDir)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(stagingRoot)
	if err != nil {
		return err
	}
	preserveAbs, _ := filepath.Abs(preserveDir)
	for _, e := range entries {
		cand := filepath.Join(stagingRoot, e.Name())
		if info, lErr := os.Lstat(cand); lErr == nil {
			if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
				return fmt.Errorf("%w: refusing to remove symlink/reparse entry %s under staging", safefs.ErrPathEscape, cand)
			}
		}
		candAbs, _ := filepath.Abs(cand)
		if preserveDir != "" && candAbs == preserveAbs {
			continue
		}
		_ = os.RemoveAll(cand)
	}
	return nil
}

func writeRuntimeSHA256Sums(gsdDir, verZipName, bundleSHA, exeSHA string) error {
	sumsLines := fmt.Sprintf("%s  %s\n%s  %s\n%s  %s\n%s  %s\n",
		bundleSHA, verZipName,
		bundleSHA, bundle.DefaultBundleFilename,
		exeSHA, platformReleaseAssetName(),
		exeSHA, platformExecutableName(),
	)
	return safefs.AtomicWriteFile(filepath.Join(gsdDir, "SHA256SUMS"), []byte(sumsLines), 0o644)
}

// RecoverInterruptedActivation deterministically rolls back or rolls forward an interrupted activation.
func RecoverInterruptedActivation(gsdDir string) error {
	return recoverInterruptedActivationWithPreserve(gsdDir, "")
}

func recoverInterruptedActivationWithPreserve(gsdDir, preserveStageDir string) error {
	intentPath := filepath.Join(gsdDir, bundle.ActivationIntentFilename)
	info, err := lstatActivationPathWithWindowsRetry(intentPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if _, lErr := os.Lstat(filepath.Join(gsdDir, "staging")); lErr == nil {
				return cleanOrphanStagingDirs(gsdDir, preserveStageDir)
			}
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: activation-intent.json is not a regular file", safefs.ErrPathEscape)
	}
	raw, err := os.ReadFile(intentPath)
	if err != nil {
		return err
	}
	var intent ActivationIntent
	if err := json.Unmarshal(raw, &intent); err != nil {
		return fmt.Errorf("corrupt activation-intent.json in %s: %w", gsdDir, err)
	}
	prevExeBakAbs, priorBundleBakAbs, err := validateActivationIntent(gsdDir, intent)
	if err != nil {
		return fmt.Errorf("invalid activation-intent.json in %s: %w", gsdDir, err)
	}

	targetVer := bundle.NormalizeSemver(intent.TargetVersion)
	targetExe := filepath.Join(gsdDir, platformExecutableName())
	verZipName := bundle.VersionedBundleFilename(targetVer)
	verZipPath := filepath.Join(gsdDir, verZipName)
	defaultZipDst := filepath.Join(gsdDir, bundle.DefaultBundleFilename)

	curRM, rmErr := ReadRuntimeManifest(gsdDir)
	if rmErr == nil && isIntentCommittedOnDisk(gsdDir, intent, curRM) {
		// Post-commit interruption: runtime-manifest.json and target artifacts match intent -> roll forward!
		rawZip, rErr := os.ReadFile(verZipPath)
		if rErr != nil {
			return fmt.Errorf("read committed bundle %s during roll-forward: %w", verZipPath, rErr)
		}
		if err := safefs.AtomicWriteFile(defaultZipDst, rawZip, 0o644); err != nil {
			return fmt.Errorf("update %s alias during roll-forward: %w", defaultZipDst, err)
		}
		if err := writeRuntimeSHA256Sums(gsdDir, verZipName, curRM.BundleSHA256, curRM.ExecutableSHA256); err != nil {
			return fmt.Errorf("write SHA256SUMS during roll-forward: %w", err)
		}
		var cleanupErr error
		if prevExeBakAbs != "" {
			if err := safefs.RemoveFileVacatePath(prevExeBakAbs); err != nil {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove executable backup %s during roll-forward: %w", prevExeBakAbs, err))
			}
		}
		if priorBundleBakAbs != "" {
			if err := safefs.RemoveFileVacatePath(priorBundleBakAbs); err != nil {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove bundle backup %s during roll-forward: %w", priorBundleBakAbs, err))
			}
		}
		if cleanupErr != nil {
			return cleanupErr
		}
		if err := safefs.RemoveFileVacatePath(intentPath); err != nil {
			return err
		}
		return safefs.SyncDirectoryDurable(gsdDir)
	}

	// Pre-commit interruption: runtime-manifest.json was NOT committed for intent -> roll back!
	if prevExeBakAbs != "" {
		backupExists, bErr := lstatRegularActivationPath(prevExeBakAbs)
		if bErr != nil {
			return fmt.Errorf("stat executable backup %s during recovery: %w", prevExeBakAbs, bErr)
		}
		if backupExists {
			needRestoreExe := false
			targetExists, tErr := lstatRegularActivationPath(targetExe)
			if tErr != nil {
				return fmt.Errorf("stat executable %s during recovery: %w", targetExe, tErr)
			}
			if !targetExists {
				needRestoreExe = true
			} else if intent.PriorManifest != nil {
				if curSHA, sErr := sha256FileHex(targetExe); sErr != nil || !strings.EqualFold(curSHA, intent.PriorManifest.ExecutableSHA256) {
					needRestoreExe = true
				}
			} else {
				needRestoreExe = true
			}
			if needRestoreExe {
				if err := removeOrQuarantineExecutable(gsdDir, targetExe); err != nil {
					return fmt.Errorf("prepare executable rollback for %s: %w", targetExe, err)
				}
				if err := safefs.RenameFileReplaceAtomic(prevExeBakAbs, targetExe); err != nil {
					return fmt.Errorf("rollback executable %s -> %s: %w", prevExeBakAbs, targetExe, err)
				}
			} else {
				if err := safefs.RemoveFileVacatePath(prevExeBakAbs); err != nil {
					return fmt.Errorf("remove superseded executable backup %s: %w", prevExeBakAbs, err)
				}
			}
		}
	} else if intent.PriorManifest == nil {
		// Fresh install with no prior executable: remove any uncommitted targetExe.
		targetExists, tErr := lstatRegularActivationPath(targetExe)
		if tErr != nil {
			return fmt.Errorf("stat fresh executable %s during recovery: %w", targetExe, tErr)
		}
		if targetExists {
			if err := removeOrQuarantineExecutable(gsdDir, targetExe); err != nil {
				return fmt.Errorf("remove uncommitted fresh executable %s: %w", targetExe, err)
			}
		}
	}

	// Restore or remove uncommitted versioned bundle archive.
	if priorBundleBakAbs != "" {
		backupExists, bErr := lstatRegularActivationPath(priorBundleBakAbs)
		if bErr != nil {
			return fmt.Errorf("stat bundle backup %s during recovery: %w", priorBundleBakAbs, bErr)
		}
		if backupExists {
			if err := safefs.RemoveFileVacatePath(verZipPath); err != nil {
				return fmt.Errorf("vacate bundle %s during recovery: %w", verZipPath, err)
			}
			if err := safefs.RenameFileReplaceAtomic(priorBundleBakAbs, verZipPath); err != nil {
				return fmt.Errorf("rollback bundle %s -> %s: %w", priorBundleBakAbs, verZipPath, err)
			}
		}
	} else if intent.CreatedTargetBundle {
		if err := safefs.RemoveFileVacatePath(verZipPath); err != nil {
			return fmt.Errorf("remove uncommitted bundle %s: %w", verZipPath, err)
		}
	}

	if intent.PriorManifest != nil {
		if err := WriteRuntimeManifestAtomic(gsdDir, *intent.PriorManifest); err != nil {
			return err
		}
		priorZipPath := filepath.Join(gsdDir, intent.PriorManifest.BundlePath)
		rawZip, rErr := os.ReadFile(priorZipPath)
		if rErr != nil {
			return fmt.Errorf("read prior bundle %s during rollback: %w", priorZipPath, rErr)
		}
		if err := safefs.AtomicWriteFile(defaultZipDst, rawZip, 0o644); err != nil {
			return fmt.Errorf("restore %s alias during rollback: %w", defaultZipDst, err)
		}
	} else {
		manifestPath := filepath.Join(gsdDir, bundle.RuntimeManifestFilename)
		if err := safefs.RemoveFileVacatePath(manifestPath); err != nil {
			return fmt.Errorf("remove uncommitted manifest %s: %w", manifestPath, err)
		}
	}

	if err := safefs.RemoveFileVacatePath(intentPath); err != nil {
		return err
	}
	return safefs.SyncDirectoryDurable(gsdDir)
}

// ActivateStagedRuntime acquires .runtime-activate.lock and executes the transactional 5-boundary activation into gsdDir.
func ActivateStagedRuntime(gsdDir string, staged StagedArtifacts, hook func(boundary string) error) (*RuntimeManifest, bool, error) {
	release, err := AcquireRuntimeActivationLock(gsdDir)
	if err != nil {
		return nil, false, err
	}
	defer release()
	return activateStagedRuntimeLocked(gsdDir, staged, hook)
}

func validateStagedRuntimeArtifacts(gsdDir string, staged StagedArtifacts) error {
	if !isValidSHA256Hex(staged.TargetBundleSHA256) || !isValidSHA256Hex(staged.TargetExeSHA256) {
		return errors.New("staged runtime provenance contains an invalid SHA-256 digest")
	}
	stagingRoot, err := ensureSafeStagingRoot(gsdDir)
	if err != nil {
		return err
	}
	targetVer := bundle.NormalizeSemver(staged.TargetVersion)
	if parsed, ok := bundle.ParseVersionedBundleFilename(staged.StagedZipPath); !ok ||
		parsed != targetVer {
		return fmt.Errorf("staged bundle filename does not bind target version %s", targetVer)
	}
	if filepath.Base(staged.StagedExePath) != platformExecutableName() {
		return fmt.Errorf("staged executable filename does not bind the platform executable")
	}
	for _, candidate := range []struct {
		path string
		sha  string
		zip  bool
	}{
		{path: staged.StagedZipPath, sha: staged.TargetBundleSHA256, zip: true},
		{path: staged.StagedExePath, sha: staged.TargetExeSHA256},
	} {
		abs, err := filepath.Abs(candidate.path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(stagingRoot, abs)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%w: staged runtime path %s escapes %s", safefs.ErrPathEscape, abs, stagingRoot)
		}
		if _, err := inspectRegularFile(abs); err != nil {
			return err
		}
		got, err := sha256FileHex(abs)
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, candidate.sha) {
			return fmt.Errorf("%w: staged runtime artifact %s (got %s, want %s)", ErrChecksumMismatch, abs, got, candidate.sha)
		}
		if candidate.zip {
			if !bundle.IsZipPath(abs) {
				return fmt.Errorf("%w: staged bundle %s is not a valid zip archive", ErrChecksumMismatch, abs)
			}
			b, err := bundle.Open(abs)
			if err != nil {
				return err
			}
			validationErr := bundle.ValidateInstallCompleteness(b)
			closeErr := b.Close()
			if validationErr != nil {
				return validationErr
			}
			if closeErr != nil {
				return closeErr
			}
		} else if err := ValidateExecutableHeader(abs, runtime.GOOS); err != nil {
			return err
		}
	}
	return nil
}

func activateStagedRuntimeLocked(gsdDir string, staged StagedArtifacts, hook func(boundary string) error) (*RuntimeManifest, bool, error) {
	// Boundary 0: recover any prior interrupted activation under lock.
	if err := recoverInterruptedActivationWithPreserve(gsdDir, filepath.Dir(staged.StagedExePath)); err != nil {
		return nil, false, err
	}
	if err := cleanOrphanStagingDirs(gsdDir, filepath.Dir(staged.StagedExePath)); err != nil {
		return nil, false, err
	}
	SweepStaleExecutableBackups(gsdDir)

	targetVer := bundle.NormalizeSemver(staged.TargetVersion)
	if !bundle.IsValidSemver(targetVer) {
		return nil, false, fmt.Errorf("invalid target version %q", staged.TargetVersion)
	}
	opID := strings.TrimSpace(staged.OpID)
	if opID == "" {
		opID = fmt.Sprintf("op-%d", time.Now().UnixNano())
	}
	if err := validateStagedRuntimeArtifacts(gsdDir, staged); err != nil {
		return nil, false, err
	}

	// Re-read authoritative runtime-manifest.json under the lock and recheck downgrade eligibility.
	var authPrior *RuntimeManifest
	if _, statErr := os.Lstat(filepath.Join(gsdDir, bundle.RuntimeManifestFilename)); statErr == nil {
		rmNow, rErr := ReadRuntimeManifest(gsdDir)
		if rErr != nil {
			return nil, false, rErr
		}
		authPrior = rmNow
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return nil, false, statErr
	} else if staged.PriorManifest != nil {
		return nil, false, errors.New("staged prior runtime manifest is not bound to on-disk provenance")
	} else {
		authPrior = nil
	}
	if authPrior != nil && bundle.CompareSemver(targetVer, authPrior.ActiveVersion) < 0 && !staged.Force {
		return nil, false, fmt.Errorf("%w (active=%s target=%s)", ErrDowngradeRefused, authPrior.ActiveVersion, targetVer)
	}

	// Ensure staged executable contents are durably flushed to disk before any activation steps.
	if err := syncFileContents(staged.StagedExePath); err != nil {
		return nil, false, fmt.Errorf("sync staged executable %s: %w", staged.StagedExePath, err)
	}

	verZipName := bundle.VersionedBundleFilename(targetVer)
	verZipDst := filepath.Join(gsdDir, verZipName)
	defaultZipDst := filepath.Join(gsdDir, bundle.DefaultBundleFilename)
	targetExe := filepath.Join(gsdDir, platformExecutableName())
	intentPath := filepath.Join(gsdDir, bundle.ActivationIntentFilename)

	// Determine whether verZipDst already exists (e.g. same-version reinstall) and prepare backup if so.
	createdTargetBundle := false
	priorBundleBakName := ""
	priorBundleBakAbs := ""
	if exists, zStatErr := lstatRegularActivationPath(verZipDst); zStatErr != nil {
		return nil, false, zStatErr
	} else if exists {
		priorBundleBakName = verZipName + ".prev.bak"
		priorBundleBakAbs = filepath.Join(gsdDir, priorBundleBakName)
		oldZipBytes, rErr := os.ReadFile(verZipDst)
		if rErr != nil {
			return nil, false, rErr
		}
		if err := safefs.AtomicWriteFile(priorBundleBakAbs, oldZipBytes, 0o644); err != nil {
			return nil, false, err
		}
	} else {
		createdTargetBundle = true
	}

	// Determine backup path for existing targetExe if present.
	hasPrevExe := false
	prevBakName := ""
	prevBakPath := ""
	if exists, statErr := lstatRegularActivationPath(targetExe); statErr != nil {
		return nil, false, statErr
	} else if exists {
		hasPrevExe = true
		prevBakName = platformExecutableName() + ".prev.bak"
		candBak := filepath.Join(gsdDir, prevBakName)
		if rmErr := safefs.RemoveFileVacatePath(candBak); rmErr != nil {
			prevVerTag := "prev"
			if authPrior != nil && authPrior.ActiveVersion != "" {
				prevVerTag = authPrior.ActiveVersion
			}
			prevBakName = fmt.Sprintf("%s.v%s.%d.bak", platformExecutableName(), prevVerTag, time.Now().UnixNano())
			candBak = filepath.Join(gsdDir, prevBakName)
		}
		prevBakPath = candBak
	}

	var prevVer string
	if authPrior != nil {
		prevVer = authPrior.ActiveVersion
	}

	// Write durable activation-intent.json BEFORE mutating verZipDst or targetExe so any crash is journaled.
	intent := ActivationIntent{
		SchemaVersion:         ActivationIntentSchemaVersion,
		OpID:                  opID,
		Phase:                 "activating",
		PreviousVersion:       prevVer,
		TargetVersion:         targetVer,
		PrevExeBackupPath:     prevBakName,
		PriorBundleBackupPath: priorBundleBakName,
		CreatedTargetBundle:   createdTargetBundle,
		StagedExePath:         staged.StagedExePath,
		TargetBundlePath:      verZipName,
		TargetBundleSHA256:    staged.TargetBundleSHA256,
		TargetExeSHA256:       staged.TargetExeSHA256,
		PriorManifest:         authPrior,
		StartedAtUTC:          time.Now().UTC().Format(time.RFC3339Nano),
	}
	intentRaw, err := json.MarshalIndent(intent, "", "  ")
	if err != nil {
		return nil, false, err
	}
	intentRaw = append(intentRaw, '\n')
	if err := safefs.AtomicWriteFile(intentPath, intentRaw, 0o644); err != nil {
		return nil, false, err
	}
	if err := safefs.SyncDirectoryDurable(gsdDir); err != nil {
		return nil, false, err
	}

	// Boundary 1: write side-by-side versioned bundle archive.
	rawZip, err := os.ReadFile(staged.StagedZipPath)
	if err != nil {
		return nil, false, err
	}
	rawZipSum := sha256.Sum256(rawZip)
	if got := hex.EncodeToString(rawZipSum[:]); !strings.EqualFold(got, staged.TargetBundleSHA256) {
		return nil, false, fmt.Errorf("%w: staged bundle changed before placement", ErrChecksumMismatch)
	}
	if err := safefs.AtomicWriteFile(verZipDst, rawZip, 0o644); err != nil {
		return nil, false, err
	}
	if hook != nil {
		if err := hook("boundary_1_bundle_placed"); err != nil {
			return nil, false, err
		}
	}

	// Boundary 2: durable intent journal checkpoint.
	if hook != nil {
		if err := hook("boundary_2_intent_written"); err != nil {
			return nil, false, err
		}
	}

	// Boundary 3: binary rename swap (existing targetExe -> prevBakPath, stagedExe -> targetExe).
	if hasPrevExe {
		if err := safefs.RenameFileReplaceAtomic(targetExe, prevBakPath); err != nil {
			activationErr := fmt.Errorf("backup existing executable %s -> %s: %w", targetExe, prevBakPath, err)
			rollbackErr := rollbackActivationBundle(verZipDst, priorBundleBakAbs, createdTargetBundle)
			if rollbackErr == nil {
				if cleanupErr := safefs.RemoveFileVacatePath(intentPath); cleanupErr != nil {
					rollbackErr = fmt.Errorf("remove activation-intent after rollback: %w", cleanupErr)
				} else if syncErr := safefs.SyncDirectoryDurable(gsdDir); syncErr != nil {
					rollbackErr = fmt.Errorf("sync activation directory after rollback: %w", syncErr)
				}
			}
			return nil, false, errors.Join(activationErr, rollbackErr)
		}
	}
	if err := safefs.RenameFileReplaceAtomic(staged.StagedExePath, targetExe); err != nil {
		activationErr := fmt.Errorf("activate staged executable %s -> %s: %w", staged.StagedExePath, targetExe, err)
		var rollbackErr error
		if hasPrevExe {
			if rErr := safefs.RenameFileReplaceAtomic(prevBakPath, targetExe); rErr != nil {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore executable %s -> %s: %w", prevBakPath, targetExe, rErr))
			}
		}
		rollbackErr = errors.Join(rollbackErr, rollbackActivationBundle(verZipDst, priorBundleBakAbs, createdTargetBundle))
		if rollbackErr == nil {
			if cleanupErr := safefs.RemoveFileVacatePath(intentPath); cleanupErr != nil {
				rollbackErr = fmt.Errorf("remove activation-intent after rollback: %w", cleanupErr)
			} else if syncErr := safefs.SyncDirectoryDurable(gsdDir); syncErr != nil {
				rollbackErr = fmt.Errorf("sync activation directory after rollback: %w", syncErr)
			}
		}
		return nil, false, errors.Join(activationErr, rollbackErr)
	}
	if err := safefs.SyncDirectoryDurable(gsdDir); err != nil {
		return nil, false, err
	}
	activatedBundleSHA, err := sha256FileHex(verZipDst)
	if err != nil {
		return nil, false, fmt.Errorf("verify activated bundle: %w", err)
	}
	activatedExeSHA, err := sha256FileHex(targetExe)
	if err != nil {
		return nil, false, fmt.Errorf("verify activated executable: %w", err)
	}
	if !strings.EqualFold(activatedBundleSHA, staged.TargetBundleSHA256) ||
		!strings.EqualFold(activatedExeSHA, staged.TargetExeSHA256) {
		return nil, false, fmt.Errorf("%w: activated artifacts no longer match staged provenance", ErrChecksumMismatch)
	}
	if hook != nil {
		if err := hook("boundary_3_binary_swapped"); err != nil {
			return nil, false, err
		}
	}

	// Boundary 4: single commit point — atomically write runtime-manifest.json.
	nowUTC := time.Now().UTC().Format(time.RFC3339)
	var installed []InstalledBundleRecord
	var rollbackBundle, rollbackExe string
	if authPrior != nil {
		rollbackBundle = authPrior.BundlePath
		for _, ib := range authPrior.InstalledBundles {
			if bundle.NormalizeSemver(ib.Version) != targetVer {
				installed = append(installed, ib)
			}
		}
	}
	if hasPrevExe && prevBakName != "" {
		rollbackExe = prevBakName
	}
	installed = append(installed, InstalledBundleRecord{
		Version:        targetVer,
		Path:           verZipName,
		SHA256:         staged.TargetBundleSHA256,
		InstalledAtUTC: nowUTC,
	})
	rm := RuntimeManifest{
		SchemaVersion:          RuntimeManifestSchemaVersion,
		LastOpID:               opID,
		ActiveVersion:          targetVer,
		ReleaseTag:             "v" + targetVer,
		ExecutablePath:         platformExecutableName(),
		ExecutableSHA256:       staged.TargetExeSHA256,
		BundlePath:             verZipName,
		BundleSHA256:           staged.TargetBundleSHA256,
		InstalledBundles:       installed,
		PreviousVersion:        prevVer,
		RollbackExecutablePath: rollbackExe,
		RollbackBundlePath:     rollbackBundle,
		UpdatedAtUTC:           nowUTC,
	}
	if err := WriteRuntimeManifestAtomic(gsdDir, rm); err != nil {
		return nil, false, err
	}
	if hook != nil {
		if err := hook("boundary_4_manifest_committed"); err != nil {
			return nil, false, err
		}
	}

	// Boundary 5: post-commit alias update, SHA256SUMS persistence, intent cleanup, and best-effort backup removal.
	if err := safefs.AtomicWriteFile(defaultZipDst, rawZip, 0o644); err != nil {
		return nil, false, err
	}
	if err := writeRuntimeSHA256Sums(gsdDir, verZipName, staged.TargetBundleSHA256, staged.TargetExeSHA256); err != nil {
		return nil, false, err
	}
	if priorBundleBakAbs != "" {
		if err := safefs.RemoveFileVacatePath(priorBundleBakAbs); err != nil {
			return nil, false, fmt.Errorf("remove committed bundle backup %s: %w", priorBundleBakAbs, err)
		}
	}

	replacedWhileInUse := false
	if hasPrevExe && prevBakPath != "" {
		probePath, probeErr := activationSiblingTempPath(prevBakPath, "gsd-del")
		if probeErr != nil {
			return nil, false, probeErr
		}
		if moveErr := safefs.RenameFileReplaceAtomic(prevBakPath, probePath); moveErr != nil {
			if errors.Is(moveErr, fs.ErrNotExist) {
				rm.RollbackExecutablePath = ""
				if err := WriteRuntimeManifestAtomic(gsdDir, rm); err != nil {
					return nil, false, fmt.Errorf("clear missing executable rollback path: %w", err)
				}
			} else {
				replacedWhileInUse = true
			}
		} else if rmErr := os.Remove(probePath); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			replacedWhileInUse = true
			if restoreErr := safefs.RenameFileReplaceAtomic(probePath, prevBakPath); restoreErr != nil {
				return nil, replacedWhileInUse, errors.Join(
					fmt.Errorf("probe stale executable backup %s: %w", prevBakPath, rmErr),
					fmt.Errorf("restore live executable backup %s -> %s: %w", probePath, prevBakPath, restoreErr),
				)
			}
		} else {
			rm.RollbackExecutablePath = ""
			if err := WriteRuntimeManifestAtomic(gsdDir, rm); err != nil {
				return nil, replacedWhileInUse, fmt.Errorf("clear removable executable rollback path: %w", err)
			}
		}
	}
	if err := safefs.RemoveFileVacatePath(intentPath); err != nil {
		return nil, replacedWhileInUse, fmt.Errorf("remove committed activation-intent: %w", err)
	}
	if err := safefs.SyncDirectoryDurable(gsdDir); err != nil {
		return nil, replacedWhileInUse, fmt.Errorf("sync committed activation: %w", err)
	}
	if hook != nil {
		if err := hook("boundary_5_complete"); err != nil {
			return nil, replacedWhileInUse, err
		}
	}
	return &rm, replacedWhileInUse, nil
}
