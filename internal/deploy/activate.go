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
	SchemaVersion      string           `json:"schema_version"`
	OpID               string           `json:"op_id"`
	Phase              string           `json:"phase"`
	PreviousVersion    string           `json:"previous_version,omitempty"`
	TargetVersion      string           `json:"target_version"`
	PrevExeBackupPath  string           `json:"prev_exe_backup_path,omitempty"`
	StagedExePath      string           `json:"staged_exe_path"`
	TargetBundlePath   string           `json:"target_bundle_path"`
	TargetBundleSHA256 string           `json:"target_bundle_sha256"`
	TargetExeSHA256    string           `json:"target_exe_sha256"`
	PriorManifest      *RuntimeManifest `json:"prior_manifest,omitempty"`
	StartedAtUTC       string           `json:"started_at_utc"`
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
}

type lockOwnerPayload struct {
	PID          int    `json:"pid"`
	StartedAtUTC string `json:"started_at_utc"`
}

// AcquireRuntimeActivationLock acquires an exclusive lock on <gsdDir>/.runtime-activate.lock.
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
	for attempt := 0; attempt < 2; attempt++ {
		if info, lErr := os.Lstat(lockAbs); lErr == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				return nil, fmt.Errorf("%w: lock leaf %s is not a regular file", ops.ErrPathEscape, lockAbs)
			}
			var owner lockOwnerPayload
			if raw, rErr := os.ReadFile(lockAbs); rErr == nil {
				_ = json.Unmarshal(raw, &owner)
			}
			if owner.PID > 0 && ops.IsProcessAlive(owner.PID) {
				return nil, ErrActivationLocked
			}
			if err := os.Remove(lockAbs); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, ErrActivationLocked
			}
		}
		f, err := os.OpenFile(lockAbs, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err != nil {
			if errors.Is(err, fs.ErrExist) {
				if attempt == 0 {
					continue
				}
				return nil, ErrActivationLocked
			}
			return nil, err
		}
		payload, _ := json.Marshal(lockOwnerPayload{
			PID:          os.Getpid(),
			StartedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		})
		_, _ = f.Write(append(payload, '\n'))
		_ = f.Sync()
		released := false
		release := func() {
			if released {
				return
			}
			released = true
			_ = f.Close()
			_ = os.Remove(lockAbs)
		}
		return release, nil
	}
	return nil, ErrActivationLocked
}

// SweepStaleExecutableBackups removes unlocked .gsd/gsd*.bak files left from prior in-use replacements.
func SweepStaleExecutableBackups(gsdDir string) {
	entries, err := os.ReadDir(gsdDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(strings.ToLower(name), "gsd") && strings.HasSuffix(strings.ToLower(name), ".bak") {
			_ = os.Remove(filepath.Join(gsdDir, name))
		}
	}
}

// RecoverInterruptedActivation deterministically rolls back or rolls forward an interrupted activation.
func RecoverInterruptedActivation(gsdDir string) error {
	intentPath := filepath.Join(gsdDir, bundle.ActivationIntentFilename)
	info, err := os.Lstat(intentPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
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
	if err := json.Unmarshal(raw, &intent); err != nil || intent.SchemaVersion != ActivationIntentSchemaVersion || !bundle.IsValidSemver(intent.TargetVersion) {
		return fmt.Errorf("corrupt activation-intent.json in %s", gsdDir)
	}

	targetVer := bundle.NormalizeSemver(intent.TargetVersion)
	targetExe := filepath.Join(gsdDir, platformExecutableName())
	defaultZipDst := filepath.Join(gsdDir, bundle.DefaultBundleFilename)

	curRM, rmErr := ReadRuntimeManifest(gsdDir)
	if rmErr == nil && curRM != nil && bundle.NormalizeSemver(curRM.ActiveVersion) == targetVer {
		// Post-commit interruption: runtime-manifest.json already committed targetVer -> roll forward!
		verZipPath := filepath.Join(gsdDir, bundle.VersionedBundleFilename(targetVer))
		if rawZip, rErr := os.ReadFile(verZipPath); rErr == nil {
			_ = ops.AtomicWriteFile(defaultZipDst, rawZip, 0o644)
		}
		if intent.PrevExeBackupPath != "" {
			_ = os.Remove(intent.PrevExeBackupPath)
		}
		if err := os.Remove(intentPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return ops.SyncDirectoryDurable(gsdDir)
	}

	// Pre-commit interruption: runtime-manifest.json was NOT committed for targetVer -> roll back!
	if intent.PrevExeBackupPath != "" {
		if _, bErr := os.Stat(intent.PrevExeBackupPath); bErr == nil {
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
				_ = os.Remove(targetExe)
				if err := os.Rename(intent.PrevExeBackupPath, targetExe); err != nil {
					return fmt.Errorf("rollback executable %s -> %s: %w", intent.PrevExeBackupPath, targetExe, err)
				}
			} else {
				_ = os.Remove(intent.PrevExeBackupPath)
			}
		}
	}
	if intent.PriorManifest != nil {
		if err := WriteRuntimeManifestAtomic(gsdDir, *intent.PriorManifest); err != nil {
			return err
		}
		priorZipPath := filepath.Join(gsdDir, intent.PriorManifest.BundlePath)
		if rawZip, rErr := os.ReadFile(priorZipPath); rErr == nil {
			_ = ops.AtomicWriteFile(defaultZipDst, rawZip, 0o644)
		}
	}
	if err := os.Remove(intentPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return ops.SyncDirectoryDurable(gsdDir)
}

// ActivateStagedRuntime executes the transactional 5-boundary activation into gsdDir.
func ActivateStagedRuntime(gsdDir string, staged StagedArtifacts, hook func(boundary string) error) (*RuntimeManifest, bool, error) {
	release, err := AcquireRuntimeActivationLock(gsdDir)
	if err != nil {
		return nil, false, err
	}
	defer release()

	// Boundary 0: recover any prior interrupted activation under lock.
	if err := RecoverInterruptedActivation(gsdDir); err != nil {
		return nil, false, err
	}
	SweepStaleExecutableBackups(gsdDir)

	targetVer := bundle.NormalizeSemver(staged.TargetVersion)
	if !bundle.IsValidSemver(targetVer) {
		return nil, false, fmt.Errorf("invalid target version %q", staged.TargetVersion)
	}
	verZipName := bundle.VersionedBundleFilename(targetVer)
	verZipDst := filepath.Join(gsdDir, verZipName)
	defaultZipDst := filepath.Join(gsdDir, bundle.DefaultBundleFilename)
	targetExe := filepath.Join(gsdDir, platformExecutableName())
	intentPath := filepath.Join(gsdDir, bundle.ActivationIntentFilename)

	// Boundary 1: write side-by-side versioned bundle archive first.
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

	// Determine backup path for existing targetExe if present.
	hasPrevExe := false
	prevBakPath := ""
	if _, statErr := os.Stat(targetExe); statErr == nil {
		hasPrevExe = true
		candBak := targetExe + ".prev.bak"
		if rmErr := os.Remove(candBak); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			prevVerTag := "prev"
			if staged.PriorManifest != nil && staged.PriorManifest.ActiveVersion != "" {
				prevVerTag = staged.PriorManifest.ActiveVersion
			}
			candBak = fmt.Sprintf("%s.v%s.%d.bak", targetExe, prevVerTag, time.Now().UnixNano())
		}
		prevBakPath = candBak
	}

	var prevVer string
	if staged.PriorManifest != nil {
		prevVer = staged.PriorManifest.ActiveVersion
	}

	// Boundary 2: write durable activation-intent.json before touching targetExe or runtime-manifest.json.
	intent := ActivationIntent{
		SchemaVersion:      ActivationIntentSchemaVersion,
		OpID:               staged.OpID,
		Phase:              "activating",
		PreviousVersion:    prevVer,
		TargetVersion:      targetVer,
		PrevExeBackupPath:  prevBakPath,
		StagedExePath:      staged.StagedExePath,
		TargetBundlePath:   verZipName,
		TargetBundleSHA256: staged.TargetBundleSHA256,
		TargetExeSHA256:    staged.TargetExeSHA256,
		PriorManifest:      staged.PriorManifest,
		StartedAtUTC:       time.Now().UTC().Format(time.RFC3339Nano),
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
	if hook != nil {
		if err := hook("boundary_2_intent_written"); err != nil {
			return nil, false, err
		}
	}

	// Boundary 3: binary rename swap (existing targetExe -> prevBakPath, stagedExe -> targetExe).
	if hasPrevExe {
		if err := os.Rename(targetExe, prevBakPath); err != nil {
			_ = os.Remove(intentPath)
			return nil, false, fmt.Errorf("backup existing executable %s -> %s: %w", targetExe, prevBakPath, err)
		}
	}
	if err := os.Rename(staged.StagedExePath, targetExe); err != nil {
		if hasPrevExe {
			_ = os.Rename(prevBakPath, targetExe)
		}
		_ = os.Remove(intentPath)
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
	if staged.PriorManifest != nil {
		rollbackBundle = staged.PriorManifest.BundlePath
		for _, ib := range staged.PriorManifest.InstalledBundles {
			if bundle.NormalizeSemver(ib.Version) != targetVer {
				installed = append(installed, ib)
			}
		}
	}
	if hasPrevExe && prevBakPath != "" {
		rollbackExe = filepath.Base(prevBakPath)
	}
	installed = append(installed, InstalledBundleRecord{
		Version:        targetVer,
		Path:           verZipName,
		SHA256:         staged.TargetBundleSHA256,
		InstalledAtUTC: nowUTC,
	})
	rm := RuntimeManifest{
		SchemaVersion:          RuntimeManifestSchemaVersion,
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

	// Boundary 5: post-commit alias update, intent cleanup, and best-effort backup removal.
	if err := ops.AtomicWriteFile(defaultZipDst, rawZip, 0o644); err != nil {
		return nil, false, err
	}
	_ = os.Remove(intentPath)
	_ = ops.SyncDirectoryDurable(gsdDir)

	replacedWhileInUse := false
	if hasPrevExe && prevBakPath != "" {
		if rmErr := os.Remove(prevBakPath); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			// On Windows, os.Remove fails with ERROR_ACCESS_DENIED / ERROR_SHARING_VIOLATION
			// while a running process still holds the old image mapped in memory.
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

