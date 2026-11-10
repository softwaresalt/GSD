package deploy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
)

func TestRuntimeActivationLockCommitPointAndCrashRecovery(t *testing.T) {
	gsdDir := filepath.Join(t.TempDir(), ".gsd")

	// (a) Exclusive lock contention fails closed with ErrActivationLocked.
	rel, err := AcquireRuntimeActivationLock(gsdDir)
	if err != nil {
		t.Fatalf("227.006-T:TestRuntimeActivationLockCommitPointAndCrashRecovery: AcquireRuntimeActivationLock failed: %v", err)
	}
	if _, err2 := AcquireRuntimeActivationLock(gsdDir); !errors.Is(err2, ErrActivationLocked) {
		rel()
		t.Fatalf("expected second AcquireRuntimeActivationLock to fail with ErrActivationLocked, got %v", err2)
	}
	rel()

	// Seed v1.6.0 via ActivateStagedRuntime.
	_, zip160, _, exe160, zipSHA160, exeSHA160, _ := buildPrebuiltReleaseFixture(t, "1.6.0")
	stage160 := filepath.Join(gsdDir, "staging", "op-160")
	_ = os.MkdirAll(stage160, 0o755)
	sZip160 := filepath.Join(stage160, "gsd-assets-v1.6.0.zip")
	sExe160 := filepath.Join(stage160, platformExecutableName())
	_ = copyFile(zip160, sZip160, 0o644)
	_ = os.WriteFile(sExe160, exe160, 0o755)

	rm160, _, err := ActivateStagedRuntime(gsdDir, StagedArtifacts{
		OpID:               "op-160",
		TargetVersion:      "1.6.0",
		StagedZipPath:      sZip160,
		StagedExePath:      sExe160,
		TargetBundleSHA256: zipSHA160,
		TargetExeSHA256:    exeSHA160,
	}, nil)
	if err != nil || rm160 == nil || rm160.ActiveVersion != "1.6.0" {
		t.Fatalf("seed v1.6.0 ActivateStagedRuntime failed: rm=%+v err=%v", rm160, err)
	}

	// Prepare v1.7.0 fixture.
	_, zip170, _, exe170, zipSHA170, exeSHA170, _ := buildPrebuiltReleaseFixture(t, "1.7.0")
	makeStaged170 := func(opID string) StagedArtifacts {
		stDir := filepath.Join(gsdDir, "staging", opID)
		_ = os.MkdirAll(stDir, 0o755)
		sZip := filepath.Join(stDir, "gsd-assets-v1.7.0.zip")
		sExe := filepath.Join(stDir, platformExecutableName())
		_ = copyFile(zip170, sZip, 0o644)
		_ = os.WriteFile(sExe, exe170, 0o755)
		curRM, _ := ReadRuntimeManifest(gsdDir)
		return StagedArtifacts{
			OpID:               opID,
			TargetVersion:      "1.7.0",
			StagedZipPath:      sZip,
			StagedExePath:      sExe,
			TargetBundleSHA256: zipSHA170,
			TargetExeSHA256:    exeSHA170,
			PriorManifest:      curRM,
		}
	}

	// (b) Crash injected at Boundary 1 (bundle placed, pre-intent): v1.6.0 remains active.
	simErr := errors.New("simulated crash")
	_, _, err = ActivateStagedRuntime(gsdDir, makeStaged170("op-b1"), func(boundary string) error {
		if boundary == "boundary_1_bundle_placed" {
			return simErr
		}
		return nil
	})
	if !errors.Is(err, simErr) {
		t.Fatalf("expected simulated crash at boundary_1, got %v", err)
	}
	if err := RecoverInterruptedActivation(gsdDir); err != nil {
		t.Fatalf("RecoverInterruptedActivation after boundary_1 failed: %v", err)
	}
	if gotPath, rErr := bundle.ResolveArchiveForVersion(gsdDir, "1.6.0"); rErr != nil || filepath.Base(gotPath) != "gsd-assets-v1.6.0.zip" {
		t.Fatalf("expected v1.6.0 still active after boundary_1 recovery, got %q (%v)", gotPath, rErr)
	}

	// (c) Crash injected at Boundary 3 (binary swapped, BEFORE runtime-manifest.json commit):
	// reader sees ErrActivationRecoveryRequired before recovery, and RecoverInterruptedActivation rolls back to v1.6.0!
	_, _, err = ActivateStagedRuntime(gsdDir, makeStaged170("op-b3"), func(boundary string) error {
		if boundary == "boundary_3_binary_swapped" {
			return simErr
		}
		return nil
	})
	if !errors.Is(err, simErr) {
		t.Fatalf("expected simulated crash at boundary_3, got %v", err)
	}
	if _, rErr := bundle.ResolveArchiveForVersion(gsdDir, "1.6.0"); !errors.Is(rErr, bundle.ErrActivationRecoveryRequired) {
		t.Fatalf("expected ErrActivationRecoveryRequired while intent is uncommitted, got %v", rErr)
	}
	if err := RecoverInterruptedActivation(gsdDir); err != nil {
		t.Fatalf("RecoverInterruptedActivation after boundary_3 failed: %v", err)
	}
	rmAfterRollback, err := ReadRuntimeManifest(gsdDir)
	if err != nil || rmAfterRollback.ActiveVersion != "1.6.0" {
		t.Fatalf("expected rollback to v1.6.0 after boundary_3 crash, got %+v (%v)", rmAfterRollback, err)
	}
	gotExeSHA, _ := sha256FileHex(filepath.Join(gsdDir, platformExecutableName()))
	if gotExeSHA != exeSHA160 {
		t.Fatalf("expected executable rolled back to v1.6.0 digest %s, got %s", exeSHA160, gotExeSHA)
	}

	// (d) Crash injected at Boundary 4 (AFTER runtime-manifest.json commit, before alias/intent cleanup):
	// RecoverInterruptedActivation rolls forward to v1.7.0!
	_, _, err = ActivateStagedRuntime(gsdDir, makeStaged170("op-b4"), func(boundary string) error {
		if boundary == "boundary_4_manifest_committed" {
			return simErr
		}
		return nil
	})
	if !errors.Is(err, simErr) {
		t.Fatalf("expected simulated crash at boundary_4, got %v", err)
	}
	if err := RecoverInterruptedActivation(gsdDir); err != nil {
		t.Fatalf("RecoverInterruptedActivation after boundary_4 failed: %v", err)
	}
	rmAfterRollforward, err := ReadRuntimeManifest(gsdDir)
	if err != nil || rmAfterRollforward.ActiveVersion != "1.7.0" {
		t.Fatalf("expected roll-forward to v1.7.0 after boundary_4 commit, got %+v (%v)", rmAfterRollforward, err)
	}
	if _, statErr := os.Stat(filepath.Join(gsdDir, bundle.ActivationIntentFilename)); !os.IsNotExist(statErr) {
		t.Fatalf("expected activation-intent.json removed after roll-forward")
	}
	gotAliasSHA, _ := sha256FileHex(filepath.Join(gsdDir, bundle.DefaultBundleFilename))
	if gotAliasSHA != zipSHA170 {
		t.Fatalf("expected gsd-assets.zip alias updated to v1.7.0 digest %s, got %s", zipSHA170, gotAliasSHA)
	}

	// (e) Same-version reinstall (v1.7.0 -> v1.7.0) interrupted at boundary_3 rolls back instead of mistaking old manifest for committed.
	_, _, err = ActivateStagedRuntime(gsdDir, makeStaged170("op-reinstall-170"), func(boundary string) error {
		if boundary == "boundary_3_binary_swapped" {
			return simErr
		}
		return nil
	})
	if !errors.Is(err, simErr) {
		t.Fatalf("expected simulated crash on same-version reinstall, got %v", err)
	}
	if _, rErr := bundle.ResolveArchiveForVersion(gsdDir, "1.7.0"); !errors.Is(rErr, bundle.ErrActivationRecoveryRequired) {
		t.Fatalf("expected ErrActivationRecoveryRequired on uncommitted same-version reinstall, got %v", rErr)
	}
	if err := RecoverInterruptedActivation(gsdDir); err != nil {
		t.Fatalf("RecoverInterruptedActivation after same-version crash failed: %v", err)
	}
	if gotExeAfter, _ := sha256FileHex(filepath.Join(gsdDir, platformExecutableName())); gotExeAfter != exeSHA170 {
		t.Fatalf("expected executable intact after same-version rollback, got %s", gotExeAfter)
	}

	// (f) Crafted activation-intent.json with path traversal in prev_exe_backup_path is rejected before mutation.
	badIntent := `{"schema_version":"1.0.0","op_id":"op-bad","target_version":"1.7.0","prev_exe_backup_path":"../escape.bak"}`
	_ = os.WriteFile(filepath.Join(gsdDir, bundle.ActivationIntentFilename), []byte(badIntent), 0o600)
	if err := RecoverInterruptedActivation(gsdDir); err == nil {
		t.Fatal("expected RecoverInterruptedActivation to reject path traversal in prev_exe_backup_path")
	}
	_ = os.Remove(filepath.Join(gsdDir, bundle.ActivationIntentFilename))
}
