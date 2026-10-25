package harnesssurfaces

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func repoRootFromTest(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func exitCodeOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("command did not run: %v", err)
	}
	return ee.ExitCode()
}

func TestHarnessVerdictHandoff(t *testing.T) {
	root := repoRootFromTest(t)
	bin := filepath.Join(t.TempDir(), "gsd-handoff.exe")
	if out, err := exec.Command("go", "build", "-o", bin, filepath.Join(root, "cmd", "gsd")).CombinedOutput(); err != nil {
		t.Fatalf("build gsd: %v\n%s", err, out)
	}

	scratch := filepath.Join(root, ".proof-scratch", "harness-resolve", fmt.Sprintf("handoff-%d-%d", os.Getpid(), time.Now().UnixNano()))
	rel, err := filepath.Rel(root, scratch)
	if err != nil {
		t.Fatal(err)
	}
	// Halt before any capture write unless Git ignores the path.
	check := exec.Command("git", "check-ignore", "-q", "--", filepath.ToSlash(filepath.Join(rel, "stdout.bin")))
	check.Dir = root
	if err := check.Run(); err != nil {
		t.Fatalf("HALT: %s is not covered by a Git ignore rule (git check-ignore: %v); refusing to write captures", rel, err)
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(scratch) })

	type run struct {
		name     string
		args     func(ws string) []string
		kind     string
		wantExit int
		wantLine string
	}
	resolve := func(ws string) []string {
		return []string{"harness", "resolve", "--workspace", ws, "--shipment", "100-S", "--json"}
	}
	runs := []run{
		{"ready", resolve, "ready", 0, "accepted HARNESS_READY NO_SURFACES_REQUIRED 0"},
		{"noharness", resolve, "noharness", 1, "accepted NO_HARNESS MANIFEST_ENTRY_NOT_FOUND 1"},
		{"unresolved", resolve, "unresolved", 2, "accepted UNRESOLVED SHIPMENT_NOT_FOUND 2"},
		{"impostor", func(ws string) []string { return []string{"harness", "bogus", "--shipment", "100-S"} }, "ready", 2, "resolver-not-observed "},
	}
	for _, r := range runs {
		ws := fixtureWorkspace(t, r.kind)
		outPath := filepath.Join(scratch, r.name+".stdout")
		errPath := filepath.Join(scratch, r.name+".stderr")
		outF, err := os.Create(outPath)
		if err != nil {
			t.Fatal(err)
		}
		errF, err := os.Create(errPath)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, r.args(ws)...)
		cmd.Stdout, cmd.Stderr = outF, errF
		status := exitCodeOf(t, cmd.Run())
		_ = outF.Close()
		_ = errF.Close()
		if status != r.wantExit {
			t.Fatalf("%s: resolver exit %d, want %d", r.name, status, r.wantExit)
		}

		var vout bytes.Buffer
		vcmd := exec.Command(bin, "harness", "verdict", "--shipment", "100-S", "--status", strconv.Itoa(status),
			"--stdout-file", outPath, "--stderr-file", errPath)
		vcmd.Stdout = &vout
		vexit := exitCodeOf(t, vcmd.Run())
		line := vout.String()
		if !strings.HasSuffix(line, "\n") || strings.Count(line, "\n") != 1 {
			t.Fatalf("%s: verdict must print exactly one line, got %q", r.name, line)
		}
		line = strings.TrimSuffix(line, "\n")
		if r.name == "impostor" {
			if vexit != 1 || !strings.HasPrefix(line, r.wantLine) {
				t.Fatalf("impostor: exit %d line %q", vexit, line)
			}
		} else if vexit != 0 || line != r.wantLine {
			t.Fatalf("%s: verdict exit %d line %q, want 0 %q", r.name, vexit, line, r.wantLine)
		}
		_ = os.Remove(outPath)
		_ = os.Remove(errPath)
	}

	// Verdict usage error is exit 2 and prints no verdict line.
	var uout bytes.Buffer
	ucmd := exec.Command(bin, "harness", "verdict", "--shipment", "100-S")
	ucmd.Stdout = &uout
	if got := exitCodeOf(t, ucmd.Run()); got != 2 || uout.Len() != 0 {
		t.Fatalf("usage error: exit %d stdout %q", got, uout.String())
	}
}
