package deploy

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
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

func TestRuntimeActivationRejectsStagedProvenanceMismatch(t *testing.T) {
	gsdDir := filepath.Join(t.TempDir(), ".gsd")
	_, zipPath, _, exeRaw, zipSHA, exeSHA, _ := buildPrebuiltReleaseFixture(t, "1.6.0")
	stage := filepath.Join(gsdDir, "staging", "mismatch")
	if err := os.MkdirAll(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	stagedZip := filepath.Join(stage, bundle.VersionedBundleFilename("1.6.0"))
	stagedExe := filepath.Join(stage, platformExecutableName())
	if err := copyFile(zipPath, stagedZip, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stagedExe, exeRaw, 0o755); err != nil {
		t.Fatal(err)
	}
	staged := StagedArtifacts{
		OpID: "mismatch", TargetVersion: "1.6.0",
		StagedZipPath: stagedZip, StagedExePath: stagedExe,
		TargetBundleSHA256: zipSHA, TargetExeSHA256: exeSHA,
	}
	if err := os.WriteFile(stagedExe, append(exeRaw, 0), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, err := ActivateStagedRuntime(gsdDir, staged, nil)
	if err == nil || !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("staged executable tamper error=%v, want ErrChecksumMismatch", err)
	}
	if _, statErr := os.Lstat(filepath.Join(gsdDir, bundle.RuntimeManifestFilename)); !os.IsNotExist(statErr) {
		t.Fatalf("activation manifest written despite tampered staging: %v", statErr)
	}
}

func TestActivateSidecarBinaryLocked(t *testing.T) {
	const marker = "244.006-T:TestActivateSidecarBinaryLocked"
	binDir := t.TempDir()
	gsdName := "sidecar"
	exeName := gsdName
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	target := filepath.Join(binDir, exeName)
	staged := filepath.Join(binDir, "staging", "op", exeName)
	if err := os.MkdirAll(filepath.Dir(staged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("new-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("fresh install", func(t *testing.T) {
		replaced, err := ActivateSidecarBinaryLocked(binDir, gsdName, staged)
		if err != nil || replaced {
			t.Fatalf("%s: fresh install replaced=%v err=%v", marker, replaced, err)
		}
		if raw, err := os.ReadFile(target); err != nil || string(raw) != "new-binary" {
			t.Fatalf("%s: installed=%q err=%v", marker, raw, err)
		}
	})

	t.Run("replacement", func(t *testing.T) {
		stage := filepath.Join(binDir, "staging", "replace", exeName)
		if err := os.MkdirAll(filepath.Dir(stage), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stage, []byte("replacement-binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		replaced, err := ActivateSidecarBinaryLocked(binDir, gsdName, stage)
		if err != nil || replaced {
			t.Fatalf("%s: replacement replaced=%v err=%v", marker, replaced, err)
		}
		if raw, err := os.ReadFile(target); err != nil || string(raw) != "replacement-binary" {
			t.Fatalf("%s: replacement=%q err=%v", marker, raw, err)
		}
		if _, err := os.Lstat(target + ".old"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: stale .old path remains: %v", marker, err)
		}
	})

	t.Run("rollback on staged rename failure", func(t *testing.T) {
		stage := filepath.Join(binDir, "staging", "rollback", exeName)
		if err := os.MkdirAll(filepath.Dir(stage), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("rollback-old"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stage, []byte("rollback-new"), 0o755); err != nil {
			t.Fatal(err)
		}
		originalRename := activateSidecarRenameFile
		activateSidecarRenameFile = func(src, dst string) error {
			if src == stage {
				return errors.New("injected staged rename failure")
			}
			return originalRename(src, dst)
		}
		t.Cleanup(func() { activateSidecarRenameFile = originalRename })
		_, err := ActivateSidecarBinaryLocked(binDir, gsdName, stage)
		if err == nil || !strings.Contains(err.Error(), "injected staged rename failure") {
			t.Fatalf("%s: expected staged rename failure, got %v", marker, err)
		}
		if raw, readErr := os.ReadFile(target); readErr != nil || string(raw) != "rollback-old" {
			t.Fatalf("%s: rollback target=%q err=%v", marker, raw, readErr)
		}
		activateSidecarRenameFile = originalRename
	})

	t.Run("windows stale old reports restart", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("Windows move-aside behavior")
		}
		stage := filepath.Join(binDir, "staging", "live", exeName)
		if err := os.MkdirAll(filepath.Dir(stage), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("running-binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stage, []byte("new-running-binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		originalRemove := activateSidecarRemoveFile
		activateSidecarRemoveFile = func(path string) error {
			if strings.HasSuffix(strings.ToLower(path), ".old") {
				return errors.New("in-use executable")
			}
			return originalRemove(path)
		}
		t.Cleanup(func() { activateSidecarRemoveFile = originalRemove })
		replaced, err := ActivateSidecarBinaryLocked(binDir, gsdName, stage)
		activateSidecarRemoveFile = originalRemove
		if err != nil || !replaced {
			t.Fatalf("%s: Windows in-use replacement replaced=%v err=%v", marker, replaced, err)
		}
	})
}

func TestActivateSidecarRollsBackOnPostRenameFailure(t *testing.T) {
	for _, mode := range []string{"fresh install sync", "replacement backup cleanup"} {
		t.Run(mode, func(t *testing.T) {
			replacement := mode == "replacement backup cleanup"
			if replacement && runtime.GOOS == "windows" {
				t.Skip("Windows retains in-use backups; covered by the restart test")
			}
			binDir := t.TempDir()
			target := filepath.Join(binDir, platformPackExecutableName("sidecar"))
			staged := filepath.Join(binDir, "new-binary")
			if err := os.WriteFile(staged, []byte("new"), 0o755); err != nil {
				t.Fatal(err)
			}
			injected := errors.New(mode)
			if replacement {
				if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
					t.Fatal(err)
				}
				remove := activateSidecarRemoveFile
				t.Cleanup(func() { activateSidecarRemoveFile = remove })
				activateSidecarRemoveFile = func(path string) error {
					if filepath.Base(path) == filepath.Base(target)+".old" {
						return injected
					}
					return remove(path)
				}
			} else {
				sync := activateSidecarSyncDir
				t.Cleanup(func() { activateSidecarSyncDir = sync })
				activateSidecarSyncDir = func(string) error { return injected }
			}
			if _, err := ActivateSidecarBinaryLocked(binDir, "sidecar", staged); !errors.Is(err, injected) {
				t.Fatalf("activation error=%v, want original error %v", err, injected)
			}
			if replacement {
				if got, err := os.ReadFile(target); err != nil || string(got) != "old" {
					t.Fatalf("replacement did not restore old target: %q, %v", got, err)
				}
			} else if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failed fresh install left a target: %v", err)
			}
		})
	}
}

func TestRuntimeActivationRejectsLinkedSidecarDirectory(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	linkDir := filepath.Join(root, "linked")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := AcquireRuntimeActivationLock(linkDir); !errors.Is(err, safefs.ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for linked activation directory, got %v", err)
	}
}
