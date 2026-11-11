//go:build unix

package verifyworkspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSafeInstalledArtifactBytes_RejectsLeafSwapWithoutBlocking(t *testing.T) {
	const childEnv = "GSD_TEST_INSTALLED_LEAF_SWAP"
	if kind := os.Getenv(childEnv); kind != "" {
		ws := t.TempDir()
		leaf := filepath.Join(ws, "artifact.md")
		if err := os.WriteFile(leaf, []byte("safe"), 0o600); err != nil {
			t.Fatal(err)
		}
		testAfterRootLstat = func() {
			switch kind {
			case "fifo":
				if err := os.Remove(leaf); err != nil {
					t.Fatal(err)
				}
				if err := syscall.Mkfifo(leaf, 0o600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Rename(leaf, filepath.Join(ws, "target.md")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("target.md", leaf); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatalf("unknown leaf replacement %q", kind)
			}
		}
		defer func() { testAfterRootLstat = nil }()
		raw, missing, err := safeInstalledArtifactBytes(ws, "artifact.md", 1024)
		if err == nil || missing || raw != nil {
			t.Fatalf("leaf swap returned bytes=%q missing=%v err=%v", raw, missing, err)
		}
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	testName := t.Name()
	for _, kind := range []string{"fifo", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, executable, "-test.run=^"+testName+"$", "-test.count=1")
			cmd.Env = append(os.Environ(), childEnv+"="+kind)
			output, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("reader blocked after %s swap: %v\n%s", kind, ctx.Err(), output)
			}
			if err != nil {
				t.Fatalf("leaf swap subprocess: %v\n%s", err, output)
			}
		})
	}
}
