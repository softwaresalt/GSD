package deploy

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/version"
)

func TestHelperLiveRunningExecutableChild(t *testing.T) {
	if os.Getenv("GSD_LIVE_EXE_CHILD") != "1" {
		return
	}
	_, _ = fmt.Fprintln(os.Stdout, "READY")
	_, _ = io.Copy(io.Discard, os.Stdin)
	os.Exit(0)
}

func buildRealExecutableReleaseFixture(t *testing.T, ver string) (dir string, zipSHA string, exeSHA string) {
	t.Helper()
	repoRoot := version.Home()
	dir = t.TempDir()
	verZipName := bundle.VersionedBundleFilename(ver)
	zipPath := filepath.Join(dir, verZipName)
	if _, err := bundle.BuildZip(repoRoot, zipPath); err != nil {
		t.Fatalf("BuildZip(%s) failed: %v", ver, err)
	}
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	selfExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	selfBytes, err := os.ReadFile(selfExe)
	if err != nil {
		t.Fatal(err)
	}
	exeBytes := append(append([]byte(nil), selfBytes...), []byte("\n#gsd-ver-"+ver+"\n")...)
	binName := platformReleaseAssetName()
	if err := os.WriteFile(filepath.Join(dir, binName), exeBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	zSum := sha256.Sum256(zipBytes)
	zipSHA = hex.EncodeToString(zSum[:])
	eSum := sha256.Sum256(exeBytes)
	exeSHA = hex.EncodeToString(eSum[:])
	sums := fmt.Sprintf("%s  %s\n%s  %s\n", zipSHA, verZipName, exeSHA, binName)
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, zipSHA, exeSHA
}

func TestRunUpdateLiveRunningExecutableAndContention(t *testing.T) {
	ws := t.TempDir()
	gsdDir := filepath.Join(ws, ".bin")
	src160, _, _ := buildRealExecutableReleaseFixture(t, "1.6.0")
	src170, _, exeSHA170 := buildRealExecutableReleaseFixture(t, "1.7.0")

	var out, errBuf bytes.Buffer
	rep160, code160 := RunUpdate(UpdateOptions{
		Workspace: ws,
		SourceDir: src160,
		Register:  "none",
	}, &out, &errBuf)
	if code160 != 0 || rep160 == nil || rep160.InstalledVersion != "1.6.0" {
		t.Fatalf("227.007-T:TestRunUpdateLiveRunningExecutableAndContention: initial v1.6.0 install failed: code=%d rep=%+v err=%s", code160, rep160, errBuf.String())
	}

	// Spawn a real child subprocess from <ws>/.bin/gsd(.exe) holding the executable image open on a blocked stdio pipe.
	targetExe := filepath.Join(gsdDir, platformExecutableName())
	cmd := exec.Command(targetExe, "-test.run=^TestHelperLiveRunningExecutableChild$")
	cmd.Env = append(os.Environ(), "GSD_LIVE_EXE_CHILD=1")
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start live child executable %s: %v", targetExe, err)
	}
	childPID := cmd.Process.Pid
	var reaped atomic.Bool
	t.Cleanup(func() {
		_ = stdinPipe.Close()
		_ = stdoutPipe.Close()
		if reaped.Load() {
			return
		}
		for _, dpid := range safefs.FindDescendantPIDs(childPID) {
			if dpid <= 1 || dpid == os.Getpid() {
				continue
			}
			if descendant, err := os.FindProcess(dpid); err == nil {
				_ = descendant.Kill()
			}
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		waitDone := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			reaped.Store(true)
			close(waitDone)
		}()
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
		}
	})

	rd := bufio.NewReader(stdoutPipe)
	line, err := rd.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "READY" {
		t.Fatalf("child did not become READY: line=%q err=%v", line, err)
	}

	// Second-contender lock refusal while .runtime-activate.lock is held.
	lockRel, err := AcquireRuntimeActivationLock(gsdDir)
	if err != nil {
		t.Fatal(err)
	}
	errBuf.Reset()
	_, codeLocked := RunUpdate(UpdateOptions{
		Workspace: ws,
		SourceDir: src170,
		Register:  "none",
	}, &out, &errBuf)
	lockRel()
	if codeLocked == 0 || !strings.Contains(errBuf.String(), ErrActivationLocked.Error()) {
		t.Fatalf("expected ErrActivationLocked when activation lock is held, got code=%d err=%s", codeLocked, errBuf.String())
	}

	// Upgrade to v1.7.0 while child subprocess holds v1.6.0 executable mapped!
	out.Reset()
	errBuf.Reset()
	rep170, code170 := RunUpdate(UpdateOptions{
		Workspace: ws,
		SourceDir: src170,
		Register:  "none",
	}, &out, &errBuf)
	if code170 != 0 || rep170 == nil {
		t.Fatalf("live upgrade to v1.7.0 failed: code=%d err=%s", code170, errBuf.String())
	}
	if rep170.PreviousVersion != "1.6.0" || rep170.InstalledVersion != "1.7.0" {
		t.Fatalf("expected PreviousVersion=1.6.0 InstalledVersion=1.7.0, got %+v", rep170)
	}
	if runtime.GOOS == "windows" {
		if !rep170.RunningBinaryReplacedWhileInUse || !rep170.RestartRequired || rep170.RestartNotice == "" {
			t.Fatalf("expected RunningBinaryReplacedWhileInUse=true and RestartRequired=true on Windows, got %+v", rep170)
		}
	}

	gotExeSHA, err := sha256FileHex(targetExe)
	if err != nil || gotExeSHA != exeSHA170 {
		t.Fatalf("expected on-disk executable SHA %s, got %s (%v)", exeSHA170, gotExeSHA, err)
	}
	for _, zName := range []string{"gsd-assets-v1.6.0.zip", "gsd-assets-v1.7.0.zip", "gsd-assets.zip"} {
		if _, err := os.Stat(filepath.Join(gsdDir, zName)); err != nil {
			t.Fatalf("expected %s present in %s: %v", zName, gsdDir, err)
		}
	}

	// Close stdin on the v1.6.0 child subprocess and confirm it exits 0 cleanly without being killed.
	_ = stdinPipe.Close()
	waitErr := cmd.Wait()
	reaped.Store(true)
	if waitErr != nil {
		t.Fatalf("expected running v1.6.0 child to exit 0 cleanly after stdin close, got %v", waitErr)
	}

	// Subsequent RunUpdate with --force sweeps the now-unlocked .prev.bak file!
	out.Reset()
	errBuf.Reset()
	_, codeSweep := RunUpdate(UpdateOptions{
		Workspace: ws,
		SourceDir: src170,
		Force:     true,
		Register:  "none",
	}, &out, &errBuf)
	if codeSweep != 0 {
		t.Fatalf("sweep RunUpdate failed: code=%d err=%s", codeSweep, errBuf.String())
	}
	if _, statErr := os.Stat(targetExe + ".prev.bak"); !os.IsNotExist(statErr) {
		t.Fatalf("expected unlocked .prev.bak swept and removed after child exit")
	}
}
