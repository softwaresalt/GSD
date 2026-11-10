package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/ops"
)

// ActivationLockFilename is the filename for the exclusive workspace runtime activation lock under .gsd/.
const ActivationLockFilename = ".runtime-activate.lock"

// ActivationIntentSchemaVersion is the schema version for .gsd/activation-intent.json.
const ActivationIntentSchemaVersion = "1.0.0"

// ErrActivationLocked reports that another install/update operation holds .runtime-activate.lock.
var ErrActivationLocked = errors.New("workspace runtime activation lock is already held by another operation")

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
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
			return nil, fmt.Errorf("%w: %s is a symlink or reparse point", ops.ErrPathEscape, gsdDir)
		}
	}
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		return nil, err
	}
	lockAbs := filepath.Join(gsdDir, ActivationLockFilename)
	return acquireOSActivationLock(lockAbs)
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
			return "", fmt.Errorf("%w: unsafe backup path %q", ops.ErrPathEscape, candidate)
		}
		abs = filepath.Join(gsdAbs, c)
	}
	rel, rErr := filepath.Rel(gsdAbs, abs)
	if rErr != nil || !isCleanSingleName(rel) {
		return "", fmt.Errorf("%w: backup path %q escapes %s", ops.ErrPathEscape, candidate, gsdAbs)
	}
	if info, lErr := os.Lstat(abs); lErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", fmt.Errorf("%w: backup path %q is not a regular file", ops.ErrPathEscape, abs)
		}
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
			return "", "", fmt.Errorf("%w: invalid executable backup basename %q", ops.ErrPathEscape, filepath.Base(prevExeBakAbs))
		}
	}
	if intent.PriorBundleBackupPath != "" {
		priorBundleBakAbs, err = resolveContainedBackupPath(gsdDir, intent.PriorBundleBackupPath)
		if err != nil {
			return "", "", err
		}
		base := strings.ToLower(filepath.Base(priorBundleBakAbs))
		if !strings.HasPrefix(base, "gsd-assets-v") || !strings.HasSuffix(base, ".zip.prev.bak") {
			return "", "", fmt.Errorf("%w: invalid bundle backup basename %q", ops.ErrPathEscape, filepath.Base(priorBundleBakAbs))
		}
	}
	return prevExeBakAbs, priorBundleBakAbs, nil
}

// SweepStaleExecutableBackups removes unlocked .gsd/gsd*.bak files left from prior in-use replacements,
// skipping all sweep deletions whenever an uncommitted activation-intent.json is present.
func SweepStaleExecutableBackups(gsdDir string) {
	if _, err := os.Lstat(filepath.Join(gsdDir, bundle.ActivationIntentFilename)); err == nil {
		return
	}
	entries, err := os.ReadDir(gsdDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "gsd") && strings.HasSuffix(lower, ".bak") {
			_ = os.Remove(filepath.Join(gsdDir, name))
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
	if err := os.Remove(targetExe); err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	quarantine := filepath.Join(gsdDir, fmt.Sprintf("%s.uncommitted.%d.bak", platformExecutableName(), time.Now().UnixNano()))
	return os.Rename(targetExe, quarantine)
}

func syncFileContents(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	sErr := f.Sync()
	cErr := f.Close()
	if sErr != nil {
		return sErr
	}
	return cErr
}

func ensureSafeStagingRoot(gsdDir string) (string, error) {
	if info, lErr := os.Lstat(gsdDir); lErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: %s is not a safe directory", ops.ErrPathEscape, gsdDir)
		}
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
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: %s is a symlink, reparse point, or non-directory", ops.ErrPathEscape, stagingRoot)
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
		return "", fmt.Errorf("%w: staging root %s escapes %s", ops.ErrPathEscape, stagingReal, gsdReal)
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
				return fmt.Errorf("%w: refusing to remove symlink/reparse entry %s under staging", ops.ErrPathEscape, cand)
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
	return ops.AtomicWriteFile(filepath.Join(gsdDir, "SHA256SUMS"), []byte(sumsLines), 0o644)
}

// RecoverInterruptedActivation deterministically rolls back or rolls forward an interrupted activation.
func RecoverInterruptedActivation(gsdDir string) error {
	return recoverInterruptedActivationWithPreserve(gsdDir, "")
}

func recoverInterruptedActivationWithPreserve(gsdDir, preserveStageDir string) error {
	intentPath := filepath.Join(gsdDir, bundle.ActivationIntentFilename)
	info, err := os.Lstat(intentPath)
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
		return fmt.Errorf("%w: activation-intent.json is not a regular file", ops.ErrPathEscape)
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
		if err := ops.AtomicWriteFile(defaultZipDst, rawZip, 0o644); err != nil {
			return fmt.Errorf("update %s alias during roll-forward: %w", defaultZipDst, err)
		}
		if err := writeRuntimeSHA256Sums(gsdDir, verZipName, curRM.BundleSHA256, curRM.ExecutableSHA256); err != nil {
			return fmt.Errorf("write SHA256SUMS during roll-forward: %w", err)
		}
		if prevExeBakAbs != "" {
			_ = os.Remove(prevExeBakAbs)
		}
		if priorBundleBakAbs != "" {
			_ = os.Remove(priorBundleBakAbs)
		}
		if err := os.Remove(intentPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return ops.SyncDirectoryDurable(gsdDir)
	}

	// Pre-commit interruption: runtime-manifest.json was NOT committed for intent -> roll back!
	if prevExeBakAbs != "" {
		if _, bErr := os.Stat(prevExeBakAbs); bErr == nil {
			needRestoreExe := false
			if _, tErr := os.Stat(targetExe); tErr != nil {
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
				if err := os.Rename(prevExeBakAbs, targetExe); err != nil {
					return fmt.Errorf("rollback executable %s -> %s: %w", prevExeBakAbs, targetExe, err)
				}
			} else {
				_ = os.Remove(prevExeBakAbs)
			}
		}
	} else if intent.PriorManifest == nil {
		// Fresh install with no prior executable: remove any uncommitted targetExe.
		if _, tErr := os.Stat(targetExe); tErr == nil {
			if err := removeOrQuarantineExecutable(gsdDir, targetExe); err != nil {
				return fmt.Errorf("remove uncommitted fresh executable %s: %w", targetExe, err)
			}
		}
	}

	// Restore or remove uncommitted versioned bundle archive.
	if priorBundleBakAbs != "" {
		if _, bErr := os.Stat(priorBundleBakAbs); bErr == nil {
			_ = os.Remove(verZipPath)
			if err := os.Rename(priorBundleBakAbs, verZipPath); err != nil {
				return fmt.Errorf("rollback bundle %s -> %s: %w", priorBundleBakAbs, verZipPath, err)
			}
		}
	} else if intent.CreatedTargetBundle {
		_ = os.Remove(verZipPath)
	}

	if intent.PriorManifest != nil {
		if err := WriteRuntimeManifestAtomic(gsdDir, *intent.PriorManifest); err != nil {
			return err
		}
		priorZipPath := filepath.Join(gsdDir, intent.PriorManifest.BundlePath)
		if rawZip, rErr := os.ReadFile(priorZipPath); rErr == nil {
			_ = ops.AtomicWriteFile(defaultZipDst, rawZip, 0o644)
		}
	} else {
		_ = os.Remove(filepath.Join(gsdDir, bundle.RuntimeManifestFilename))
	}

	if err := os.Remove(intentPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return ops.SyncDirectoryDurable(gsdDir)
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
	} else {
		authPrior = staged.PriorManifest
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
	if _, zStatErr := os.Stat(verZipDst); zStatErr == nil {
		priorBundleBakName = verZipName + ".prev.bak"
		priorBundleBakAbs = filepath.Join(gsdDir, priorBundleBakName)
		oldZipBytes, rErr := os.ReadFile(verZipDst)
		if rErr != nil {
			return nil, false, rErr
		}
		if err := ops.AtomicWriteFile(priorBundleBakAbs, oldZipBytes, 0o644); err != nil {
			return nil, false, err
		}
	} else {
		createdTargetBundle = true
	}

	// Determine backup path for existing targetExe if present.
	hasPrevExe := false
	prevBakName := ""
	prevBakPath := ""
	if _, statErr := os.Stat(targetExe); statErr == nil {
		hasPrevExe = true
		prevBakName = platformExecutableName() + ".prev.bak"
		candBak := filepath.Join(gsdDir, prevBakName)
		if rmErr := os.Remove(candBak); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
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
	if err := ops.AtomicWriteFile(intentPath, intentRaw, 0o644); err != nil {
		return nil, false, err
	}
	if err := ops.SyncDirectoryDurable(gsdDir); err != nil {
		return nil, false, err
	}

	// Boundary 1: write side-by-side versioned bundle archive.
	rawZip, err := os.ReadFile(staged.StagedZipPath)
	if err != nil {
		return nil, false, err
	}
	if err := ops.AtomicWriteFile(verZipDst, rawZip, 0o644); err != nil {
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
		if err := os.Rename(targetExe, prevBakPath); err != nil {
			if priorBundleBakAbs != "" {
				_ = os.Remove(verZipDst)
				_ = os.Rename(priorBundleBakAbs, verZipDst)
			} else if createdTargetBundle {
				_ = os.Remove(verZipDst)
			}
			_ = os.Remove(intentPath)
			return nil, false, fmt.Errorf("backup existing executable %s -> %s: %w", targetExe, prevBakPath, err)
		}
	}
	if err := os.Rename(staged.StagedExePath, targetExe); err != nil {
		restoreOK := true
		if hasPrevExe {
			if rErr := os.Rename(prevBakPath, targetExe); rErr != nil {
				restoreOK = false
			}
		}
		if restoreOK {
			if priorBundleBakAbs != "" {
				_ = os.Remove(verZipDst)
				_ = os.Rename(priorBundleBakAbs, verZipDst)
			} else if createdTargetBundle {
				_ = os.Remove(verZipDst)
			}
			_ = os.Remove(intentPath)
		}
		return nil, false, fmt.Errorf("activate staged executable %s -> %s: %w", staged.StagedExePath, targetExe, err)
	}
	if err := ops.SyncDirectoryDurable(gsdDir); err != nil {
		return nil, false, err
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
	if err := ops.AtomicWriteFile(defaultZipDst, rawZip, 0o644); err != nil {
		return nil, false, err
	}
	if err := writeRuntimeSHA256Sums(gsdDir, verZipName, staged.TargetBundleSHA256, staged.TargetExeSHA256); err != nil {
		return nil, false, err
	}
	if priorBundleBakAbs != "" {
		_ = os.Remove(priorBundleBakAbs)
	}
	_ = os.Remove(intentPath)
	_ = ops.SyncDirectoryDurable(gsdDir)

	replacedWhileInUse := false
	if hasPrevExe && prevBakPath != "" {
		if rmErr := os.Remove(prevBakPath); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			replacedWhileInUse = true
		} else {
			rm.RollbackExecutablePath = ""
			_ = WriteRuntimeManifestAtomic(gsdDir, rm)
		}
	}
	if hook != nil {
		if err := hook("boundary_5_complete"); err != nil {
			return nil, replacedWhileInUse, err
		}
	}
	return &rm, replacedWhileInUse, nil
}

