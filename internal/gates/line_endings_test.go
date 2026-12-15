package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/ops"
)

func lineEndingTestCommand(t *testing.T, timeout time.Duration, name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	return cmd, cancel
}

func TestManifestArtifactsPinnedToLFInGitattributes(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Artifacts []struct {
			Path string `yaml:"path"`
		} `yaml:"artifacts"`
	}
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Artifacts) == 0 {
		t.Fatal("harness manifest contains no artifacts")
	}
	paths := []string{
		".github/copilot-instructions.md",
		".github/instructions/output-timestamps.instructions.md",
		".mcp.json",
	}
	for _, artifact := range manifest.Artifacts {
		if artifact.Path == "" {
			t.Fatal("manifest artifact has an empty path")
		}
		paths = append(paths, artifact.Path)
	}
	seen := make(map[string]bool)
	var uniquePaths []string
	for _, path := range paths {
		if !seen[path] {
			seen[path] = true
			uniquePaths = append(uniquePaths, path)
		}
	}
	cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", append([]string{"check-attr", "-z", "eol", "--"}, uniquePaths...)...)
	defer cancel()
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git check-attr: %v", err)
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(fields) != 3*len(uniquePaths) {
		t.Fatalf("expected one attribute result per path, got %q", out)
	}
	for i := 0; i < len(fields); i += 3 {
		path, attribute, value := fields[i], fields[i+1], fields[i+2]
		if !seen[path] {
			t.Fatalf("unexpected or duplicate attribute result for %q", path)
		}
		delete(seen, path)
		if attribute != "eol" || value != "lf" {
			t.Errorf("%s: %s = %s, want eol = lf", path, attribute, value)
		}
	}
	if len(seen) != 0 {
		t.Fatalf("missing attribute results: %v", seen)
	}

	for _, tc := range []struct {
		name     string
		executed string
		empty    string
	}{
		{
			name:     "text",
			executed: "ok example/executed 0.1s\n",
			empty:    "ok example/empty 0.1s [no tests to run]\n",
		},
		{
			name: "json",
			executed: `{"Action":"run","Package":"example/executed","Test":"TestOne"}` + "\n" +
				`{"Action":"pass","Package":"example/executed","Test":"TestOne","Elapsed":0.001}` + "\n" +
				`{"Action":"pass","Package":"example/executed","Elapsed":0.1}` + "\n",
			empty: `{"Action":"output","Package":"example/empty","Output":"testing: warning: no tests to run\n"}` + "\n" +
				`{"Action":"output","Package":"example/empty","Output":"ok example/empty 0.1s [no tests to run]\n"}` + "\n" +
				`{"Action":"pass","Package":"example/empty","Elapsed":0.1}` + "\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, output := range []string{tc.empty + tc.executed, tc.executed + tc.empty} {
				if err := ValidateNonVacuousTestRun([]byte(output), nil, 0); err != nil {
					t.Errorf("mixed executed and empty packages refused: %v\n%s", err, output)
				}
			}
		})
	}
}

const lineEndingMarkerPrefix = "229.004-T:"

func recoverLineEndingStub(t *testing.T) {
	t.Helper()
	if value := recover(); value != nil {
		marker := lineEndingMarkerPrefix + t.Name()
		if value != marker {
			t.Fatalf("unexpected panic: %v; expected %s", value, marker)
		}
		t.Fatalf("%s", marker)
	}
}

func TestLineEndingHarnessMarkersAreDistinct(t *testing.T) {
	names := []string{
		"TestEvaluateLineEndingPreflight_NonMutatingRecallAndSpeed",
		"TestValidateNonVacuousTestRun_RejectsNoTests",
		"TestRunGateCheck_ZeroExitVacuousTestRunFailsClosed",
	}
	seen := map[string]bool{}
	for _, name := range names {
		marker := lineEndingMarkerPrefix + name
		if seen[marker] {
			t.Fatalf("duplicate marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation(t *testing.T) {
	const marker = "239.007-T:TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation"

	t.Run("canceled entry", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := EvaluateLineEndingPreflightContext(ctx, t.TempDir(), nil)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: canceled entry returned %v", marker, err)
		}
	})

	t.Run("worker dispatch cancellation", func(t *testing.T) {
		root := t.TempDir()
		for i := 0; i < 32; i++ {
			name := filepath.Join(root, fmt.Sprintf("file-%02d.txt", i))
			if err := os.WriteFile(name, []byte("clean\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", "init", "-q")
		defer cancel()
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}

		ctx, cancel := context.WithCancel(context.Background())
		var reads atomic.Int32
		previous := testHookBeforePreflightLeafLstat
		t.Cleanup(func() { testHookBeforePreflightLeafLstat = previous })
		testHookBeforePreflightLeafLstat = func(string) {
			reads.Add(1)
			cancel()
		}

		done := make(chan error, 1)
		go func() {
			_, err := EvaluateLineEndingPreflightContext(ctx, root, nil)
			done <- err
		}()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s: worker cancellation returned %v", marker, err)
			}
			if got := reads.Load(); got == 0 || got >= 32 {
				t.Errorf("%s: worker reads after cancellation = %d, want 1..31", marker, got)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%s: producer/worker cancellation deadlocked", marker)
		}
	})

	t.Run("ops delegation preserves sentinel", func(t *testing.T) {
		err := ValidateNonVacuousTestRun([]byte("ok example/pkg 0.1s [no tests to run]\n"), nil, 0)
		if !errors.Is(err, ops.ErrVacuousTestRunRefused) {
			t.Errorf("%s: gates validator did not preserve ops sentinel: %v", marker, err)
		}
	})
}

func TestEvaluateLineEndingPreflight_NonMutatingRecallAndSpeed(t *testing.T) {
	defer recoverLineEndingStub(t)
	root := t.TempDir()
	fixtures := map[string][]byte{
		"crlf.txt":   []byte("a\r\nb\r\n"),
		"mixed.txt":  []byte("a\nb\r\n"),
		"bom.txt":    []byte("\xef\xbb\xbfhello\n"),
		"script.bat": []byte("@echo off\r\n"),
		"binary.bin": []byte{0, '\r', '\n'},
		"clean.txt":  []byte("ok\n"),
	}
	for name, content := range fixtures {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "--", "crlf.txt"}} {
		cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
		defer cancel()
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	start := time.Now()
	report, err := EvaluateLineEndingPreflight(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed >= 30*time.Second {
		t.Fatalf("preflight exceeded budget: %s", elapsed)
	}
	if report.CRLFCount != 2 || report.MixedNewlineCount != 1 || report.BOMCount != 1 {
		t.Errorf("unexpected counts: %+v", report)
	}
	wantOffsets := map[string]int64{"crlf.txt": 1, "mixed.txt": 3, "bom.txt": 0}
	for _, finding := range report.Files {
		if offset, ok := wantOffsets[finding.Path]; ok {
			if finding.FirstOffendingByteOffset != offset {
				t.Errorf("%s offset = %d, want %d", finding.Path, finding.FirstOffendingByteOffset, offset)
			}
			delete(wantOffsets, finding.Path)
		} else {
			t.Errorf("unexpected finding: %+v", finding)
		}
	}
	if len(wantOffsets) != 0 {
		t.Errorf("missing findings: %v", wantOffsets)
	}
	for name, before := range fixtures {
		after, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || !bytes.Equal(before, after) {
			t.Errorf("%s was modified or unreadable: %v", name, err)
		}
	}
}

func TestValidateNonVacuousTestRun_RejectsNoTests(t *testing.T) {
	defer recoverLineEndingStub(t)
	cases := []struct {
		stdout, stderr string
		refused        bool
	}{
		{"ok example/pkg 0.1s [no tests to run]\n", "", true},
		{"", "testing: warning: no tests to run\n", true},
		{"0 tests executed\n", "", true},
		{"ok example/a 0.1s [no tests to run]\nok example/b 0.1s\n", "", false},
		{"ok example/b 0.1s\n", "testing: warning: no tests to run\n", false},
	}
	for _, tc := range cases {
		err := ValidateNonVacuousTestRun([]byte(tc.stdout), []byte(tc.stderr), 0)
		if tc.refused && (err == nil || !strings.Contains(err.Error(), "VACUOUS_TEST_RUN_REFUSED")) {
			t.Errorf("expected refusal for %q %q, got %v", tc.stdout, tc.stderr, err)
		}
		if !tc.refused && err != nil {
			t.Errorf("non-vacuous run refused: %v", err)
		}
	}
}

func TestRunGateCheck_ZeroExitVacuousTestRunFailsClosed(t *testing.T) {
	defer recoverLineEndingStub(t)
	previous := RunSubprocessGateFunc
	t.Cleanup(func() { RunSubprocessGateFunc = previous })
	RunSubprocessGateFunc = func([]string, string, time.Duration) (int, string, string, bool, error) {
		return 0, "ok example/pkg 0.1s [no tests to run]\n", "", false, nil
	}
	result := RunGateCheck(CheckCommand{
		Name: "test", CheckType: "test", Command: "go test ./...", Required: true,
	}, t.TempDir(), nil)
	if result.Passed || !strings.Contains(result.FailureReason, "VACUOUS_TEST_RUN_REFUSED") {
		t.Fatalf("vacuous test run passed or missing reason: %+v", result)
	}
}

func TestLineEndingPreflightBaselineAndPathSelection(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".gsd/worktree-baseline.json", `{"schema_version":"1.0.0","shipment_id":"229-S","foreign_paths":{"foreign.txt":{},"owned/file.txt":{}}}`)
	write(".backlogit/queue/229-S.md", "---\nid: 229-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 229.004-T\n---\n")
	write(".backlogit/queue/229.004-T.md", "---\nid: 229.004-T\nartifact_type: task\n---\n## File Budget\n- `owned/file.txt`\n")
	write("foreign.txt", "foreign\r\n")
	write("owned/file.txt", "owned\r\n")
	write("new.txt", "new\r\n")
	cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", "init", "-q")
	defer cancel()
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	report, err := EvaluateLineEndingPreflight(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.CRLFCount != 2 {
		t.Fatalf("foreign file was included or owned file omitted: %+v", report)
	}
	report, err = EvaluateLineEndingPreflight(root, []string{"owned"})
	if err != nil || len(report.Files) != 1 || report.Files[0].Path != "owned/file.txt" {
		t.Fatalf("path selection: %+v, %v", report, err)
	}
	report, err = EvaluateLineEndingPreflight(root, []string{"foreign.txt"})
	if err != nil || len(report.Files) != 0 {
		t.Fatalf("foreign selection bypassed shipment ownership: %+v, %v", report, err)
	}
	if _, err := EvaluateLineEndingPreflight(root, []string{"../outside"}); err == nil {
		t.Fatal("escaping path accepted")
	}
}

func TestLineEndingPreflightExceptionsAndByteOffsets(t *testing.T) {
	root := t.TempDir()
	cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", "init", "-q")
	defer cancel()
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	files := map[string][]byte{
		"batch.CMD": []byte("\xef\xbb\xbfok\r\n"),
		"raw.patch": []byte("a\r\n"),
		"bad.txt":   []byte("x\r\ny\n"),
		"invalid":   {0xff, '\r', '\n'},
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report, err := EvaluateLineEndingPreflight(root, nil)
	if err != nil || report.CRLFCount != 1 || report.MixedNewlineCount != 1 || report.BOMCount != 1 {
		t.Fatalf("exception handling: %+v, %v", report, err)
	}
	if len(report.Files) != 2 || report.Files[0].Path != "bad.txt" || report.Files[0].FirstOffendingByteOffset != 1 || report.Files[1].Path != "batch.CMD" || report.Files[1].FirstOffendingByteOffset != 0 {
		t.Fatalf("offsets/order: %+v", report.Files)
	}
	if report.Files[0].Expected != "LF, UTF-8 without BOM" || report.Files[0].Actual != "mixed LF/CRLF" || report.Files[1].Actual != "UTF-8 BOM" {
		t.Fatalf("missing expected/actual classes: %+v", report.Files)
	}
}

func TestNonVacuousGateMixedPackagesAndFailures(t *testing.T) {
	cases := []struct {
		out, errout string
		exit        int
		refused     bool
	}{
		{"? example/a [no test files]\nok example/b 0.1s [no tests to run]\n", "", 0, true},
		{"ok example/a 0.1s [no tests to run]\nok example/b 0.1s (cached)\n", "", 0, false},
		{"=== RUN   TestOne\n--- PASS: TestOne (0.00s)\nPASS\n", "testing: warning: no tests to run\n", 0, false},
		{"0 tests executed\n", "", 1, false},
		{"ordinary test output\n", "", 0, false},
		{`{"Action":"output","Output":"testing: warning: no tests to run\n"}` + "\n", "", 0, true},
		{`{"Action":"output","Output":"? example/pkg\t[no test files]\n"}` + "\n", "", 0, true},
		{`{"Action":"run","Test":"TestOne"}` + "\n" + `{"Action":"output","Output":"testing: warning: no tests to run\n"}`, "", 0, false},
		{"running 3 tests\ntest result: ok. 3 passed; 0 failed; 0 ignored\nDoc-tests crate\nrunning 0 tests\ntest result: ok. 0 passed; 0 failed; 0 ignored\n", "", 0, false},
		{"", "----------------------------------------------------------------------\nRan 0 tests in 0.000s\n\nOK\n", 0, true},
		{"", "----------------------------------------------------------------------\nRan 2 tests in 0.001s\n\nOK\n", 0, false},
	}
	for _, tc := range cases {
		err := ValidateNonVacuousTestRun([]byte(tc.out), []byte(tc.errout), tc.exit)
		if (err != nil) != tc.refused {
			t.Errorf("output %q stderr %q exit %d: %v", tc.out, tc.errout, tc.exit, err)
		}
	}
}

func TestRunGateCheckMixedPackagesRemainPassing(t *testing.T) {
	previous := RunSubprocessGateFunc
	t.Cleanup(func() { RunSubprocessGateFunc = previous })
	RunSubprocessGateFunc = func([]string, string, time.Duration) (int, string, string, bool, error) {
		return 0, "ok example/a 0.1s [no tests to run]\nok example/b 0.1s\n", "", false, nil
	}
	result := RunGateCheck(CheckCommand{
		Name: "test", CheckType: "test", Command: "go test ./...", Required: true,
	}, t.TempDir(), nil)
	if !result.Passed {
		t.Fatalf("non-vacuous multi-package run failed: %+v", result)
	}
}

func TestGatesCarryForwardPathCharsetAndStrictUTCTimestampZ(t *testing.T) {
	const marker = "234.018-T:TestGatesCarryForwardPathCharsetAndStrictUTCTimestampZ"

	for _, tc := range []struct {
		path    string
		isDir   bool
		wantErr bool
	}{
		{".gsd/state_1-a.json", false, false},
		{".gsd/cache/", true, false},
		{".gsd/bad$char", false, true},
		{".gsd/a@b", false, true},
		{".gsd/gates/foo", false, true},
	} {
		err := validateCarryForwardPath(tc.path, tc.isDir)
		if (err != nil) != tc.wantErr {
			t.Fatalf("%s: validateCarryForwardPath(%q, %t) = %v, wantErr=%t", marker, tc.path, tc.isDir, err, tc.wantErr)
		}
	}

	for _, tc := range []struct {
		ts   string
		want bool
	}{
		{"2026-11-14T20:00:00Z", true},
		{"2026-11-14T20:00:00.123456789Z", true},
		{"2026-11-14T20:00:00+00:00", false},
		{"2026-11-14 20:00:00Z", false},
		{"2026-02-30T20:00:00Z", false},
		{"2026-11-14T25:00:00Z", false},
	} {
		if got := IsStrictUTCTimestampZ(tc.ts); got != tc.want {
			t.Fatalf("%s: IsStrictUTCTimestampZ(%q) = %t, want %t", marker, tc.ts, got, tc.want)
		}
	}
}

func TestClassifyManagedTextPath_R11ClassesAndZeroMutation(t *testing.T) {
	cases := []struct {
		path   string
		sample []byte
		want   string
	}{
		{"diffs/a.patch", []byte{0x00, 0xff}, string(ManagedTextUnmanaged)},
		{"fixtures/a.raw", []byte{0xff, 0xfe}, string(ManagedTextUnmanaged)},
		{"fixtures/a.golden", []byte("a\r\n"), string(ManagedTextUnmanaged)},
		{".backlogit/archive/checkpoints/c.json", []byte("{}"), string(ManagedTextUnmanaged)},
		{"assets/logo.png", []byte("PNG"), string(ManagedTextBinaryRaw)},
		{"docs/nul.md", []byte("a\x00b"), string(ManagedTextBinaryRaw)},
		{"scripts/run.bat", []byte("@echo off\r\n"), string(ManagedTextCRLFException)},
		{"scripts/run.CMD", []byte("@echo off\r\n"), string(ManagedTextCRLFException)},
		{"docs/guide.md", []byte("# Guide\n"), string(ManagedTextLF)},
	}
	for _, tc := range cases {
		if got := string(ClassifyManagedTextPath(tc.path, tc.sample)); got != tc.want {
			t.Fatalf("ClassifyManagedTextPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestEvaluateLineEndingPreflight_R14ElapsedMSMissingEOFNewlineAndBatCmdException(t *testing.T) {
	root := t.TempDir()
	fixtures := map[string][]byte{
		"clean.md":    []byte("# Clean\n"),
		"no_eof.md":   []byte("text"),
		"lone_cr.md":  []byte("one\rtwo\n"),
		"ok.bat":      []byte("@echo off\r\necho ok\r\n"),
		"lone.cmd":    []byte("@echo off\rrem\r\n"),
		"no_eof.bat":  []byte("@echo off\r\nrem"),
		"keep.raw":    []byte("\xef\xbb\xbfraw\r\nno_nl"),
		"binary.bin":  {0x00, '\r', '\n'},
		"bom_crlf.md": []byte("\xef\xbb\xbfa\r\nb\n"),
	}
	for name, content := range fixtures {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", "init", "-q")
	defer cancel()
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	report, err := EvaluateLineEndingPreflight(root, nil)
	if err != nil {
		t.Fatalf("EvaluateLineEndingPreflight: %v", err)
	}
	if report.ScannedCount != len(fixtures) {
		t.Fatalf("ScannedCount = %d, want %d", report.ScannedCount, len(fixtures))
	}
	if report.ElapsedMS < 0 {
		t.Fatalf("ElapsedMS = %d, want >= 0", report.ElapsedMS)
	}
	if report.LoneCRCount != 2 {
		t.Fatalf("LoneCRCount = %d, want 2 (files=%v)", report.LoneCRCount, report.LoneCRFiles)
	}
	if report.MissingEOFNewlineCount != 2 {
		t.Fatalf("MissingEOFNewlineCount = %d, want 2 (files=%v)", report.MissingEOFNewlineCount, report.MissingEOFNewlineFiles)
	}
	if report.CRLFCount != 1 || report.MixedNewlineCount != 1 || report.BOMCount != 1 {
		t.Fatalf("unexpected counts: %+v", report)
	}
	if len(report.Files) == 0 || report.Files[0].Class == "" {
		t.Fatalf("expected LineEndingFinding.Class populated: %+v", report.Files)
	}
	for name, before := range fixtures {
		after, rerr := os.ReadFile(filepath.Join(root, name))
		if rerr != nil || !bytes.Equal(before, after) {
			t.Fatalf("%s mutated or unreadable: %v", name, rerr)
		}
	}

	// CLI-level regression checks for missing EOF newline ("text") and lone CR ("one\rtwo\n")
	// in both --json and text modes.
	binPath := filepath.Join(t.TempDir(), "gsd-test-bin")
	if filepath.Separator == '\\' {
		binPath += ".exe"
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	buildCmd, cancelBuild := lineEndingTestCommand(t, 2*time.Minute, "go", "build", "-o", binPath, "./cmd/gsd")
	defer cancelBuild()
	buildCmd.Dir = repoRoot
	if out, berr := buildCmd.CombinedOutput(); berr != nil {
		t.Fatalf("build gsd cli: %v: %s", berr, out)
	}

	for _, tc := range []struct {
		name      string
		filename  string
		content   []byte
		wantToken string
	}{
		{name: "missing_eof_newline", filename: "missing_eof.txt", content: []byte("text"), wantToken: "missing_eof_newline_count"},
		{name: "lone_cr", filename: "lone_cr.txt", content: []byte("one\rtwo\n"), wantToken: "lone_cr"},
	} {
		t.Run("cli_"+tc.name, func(t *testing.T) {
			ws := t.TempDir()
			if err := os.WriteFile(filepath.Join(ws, tc.filename), tc.content, 0o600); err != nil {
				t.Fatal(err)
			}
			initCmd, cancelInit := lineEndingTestCommand(t, 30*time.Second, "git", "init", "-q")
			defer cancelInit()
			initCmd.Dir = ws
			if out, ierr := initCmd.CombinedOutput(); ierr != nil {
				t.Fatalf("git init: %v: %s", ierr, out)
			}
			for _, mode := range []string{"json", "text"} {
				args := []string{"gate", "line-endings", "--workspace", ws}
				if mode == "json" {
					args = append(args, "--json")
				}
				cliCmd, cancelCLI := lineEndingTestCommand(t, 30*time.Second, binPath, args...)
				defer cancelCLI()
				out, cerr := cliCmd.CombinedOutput()
				var exitErr *exec.ExitError
				if !errors.As(cerr, &exitErr) || exitErr.ExitCode() != 1 {
					t.Fatalf("mode=%s expected exit code 1, got err=%v output=%s", mode, cerr, out)
				}
				if !strings.Contains(string(out), tc.wantToken) || !strings.Contains(string(out), tc.filename) {
					t.Fatalf("mode=%s output missing %q or %q:\n%s", mode, tc.wantToken, tc.filename, out)
				}
			}
		})
	}

	// Clean committed tracked LF file lacking a trailing newline must also be flagged.
	t.Run("committed_clean_tracked_missing_eof_newline", func(t *testing.T) {
		ws := t.TempDir()
		runGit := func(args ...string) {
			cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
			defer cancel()
			cmd.Dir = ws
			if out, gerr := cmd.CombinedOutput(); gerr != nil {
				t.Fatalf("git %v: %v: %s", args, gerr, out)
			}
		}
		runGit("init", "-q")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		runGit("config", "core.autocrlf", "false")
		if err := os.WriteFile(filepath.Join(ws, "tracked_no_eof.md"), []byte("line1\nline2"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", "tracked_no_eof.md")
		runGit("commit", "-q", "-m", "init")
		rep, rerr := EvaluateLineEndingPreflight(ws, nil)
		if rerr != nil {
			t.Fatalf("EvaluateLineEndingPreflight: %v", rerr)
		}
		if rep.MissingEOFNewlineCount != 1 || len(rep.MissingEOFNewlineFiles) != 1 || rep.MissingEOFNewlineFiles[0] != "tracked_no_eof.md" {
			t.Fatalf("committed clean tracked missing EOF newline not flagged: %+v", rep)
		}
	})

	t.Run("exact_8192_byte_invalid_utf8_excluded", func(t *testing.T) {
		ws := t.TempDir()
		initCmd, cancelInit := lineEndingTestCommand(t, 30*time.Second, "git", "init", "-q")
		defer cancelInit()
		initCmd.Dir = ws
		if out, ierr := initCmd.CombinedOutput(); ierr != nil {
			t.Fatalf("git init: %v: %s", ierr, out)
		}
		exact8k := append(bytes.Repeat([]byte("a"), 8191), 0xc3)
		if err := os.WriteFile(filepath.Join(ws, "exact8k.md"), exact8k, 0o600); err != nil {
			t.Fatal(err)
		}
		rep, rerr := EvaluateLineEndingPreflight(ws, nil)
		if rerr != nil {
			t.Fatalf("EvaluateLineEndingPreflight: %v", rerr)
		}
		if rep.ScannedCount != 1 || rep.MissingEOFNewlineCount != 0 || len(rep.Files) != 0 {
			t.Fatalf("exact 8192-byte invalid UTF-8 file must be excluded as binary-raw: %+v", rep)
		}
	})

	t.Run("clean_tracked_file_with_lone_cr_flagged", func(t *testing.T) {
		ws := t.TempDir()
		runGit := func(args ...string) {
			cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
			defer cancel()
			cmd.Dir = ws
			if out, gerr := cmd.CombinedOutput(); gerr != nil {
				t.Fatalf("git %v: %v: %s", args, gerr, out)
			}
		}
		runGit("init", "-q")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		runGit("config", "core.autocrlf", "false")
		if err := os.WriteFile(filepath.Join(ws, "clean_lone_cr.md"), []byte("line1\nline2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", "clean_lone_cr.md")
		runGit("commit", "-q", "-m", "init")
		runGit("update-index", "--assume-unchanged", "clean_lone_cr.md")
		if err := os.WriteFile(filepath.Join(ws, "clean_lone_cr.md"), []byte("line1\rline2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		rep, rerr := EvaluateLineEndingPreflight(ws, nil)
		if rerr != nil {
			t.Fatalf("EvaluateLineEndingPreflight: %v", rerr)
		}
		if rep.LoneCRCount != 1 || len(rep.LoneCRFiles) != 1 || rep.LoneCRFiles[0] != "clean_lone_cr.md" {
			t.Fatalf("clean tracked lone CR not flagged: %+v", rep)
		}
	})
}

func TestEvaluateLineEndingPreflight_SanitizedGitEnvAndHandleBoundSameFile(t *testing.T) {
	const marker = "238.003-T:TestEvaluateLineEndingPreflight_SanitizedGitEnvAndHandleBoundSameFile"

	t.Run("poisoned git env vars are scrubbed", func(t *testing.T) {
		ws := t.TempDir()
		runGit := func(args ...string) {
			t.Helper()
			cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
			defer cancel()
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		runGit("init", "-q")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		if err := os.WriteFile(filepath.Join(ws, "clean.md"), []byte("hello\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit("add", "clean.md")
		runGit("commit", "-q", "-m", "init")

		poison := filepath.Join(t.TempDir(), "nonexistent.git")
		t.Setenv("GIT_DIR", poison)
		t.Setenv("GIT_WORK_TREE", filepath.Join(t.TempDir(), "missing-wt"))
		t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "missing-idx"))

		rep, err := EvaluateLineEndingPreflight(ws, nil)
		if err != nil {
			t.Fatalf("%s: expected poisoned GIT_* env vars to be scrubbed, got %v", marker, err)
		}
		if rep.ScannedCount != 1 {
			t.Fatalf("%s: expected ScannedCount=1, got %+v", marker, rep)
		}
	})

	t.Run("deleted tracked file and deleted parent directory skip cleanly", func(t *testing.T) {
		ws := t.TempDir()
		runGit := func(args ...string) {
			t.Helper()
			cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
			defer cancel()
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		runGit("init", "-q")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		if err := os.MkdirAll(filepath.Join(ws, "nested", "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "nested", "sub", "gone.md"), []byte("gone\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "keep.md"), []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit("add", ".")
		runGit("commit", "-q", "-m", "init")
		if err := os.RemoveAll(filepath.Join(ws, "nested")); err != nil {
			t.Fatal(err)
		}
		rep, err := EvaluateLineEndingPreflight(ws, nil)
		if err != nil {
			t.Fatalf("%s: expected deleted file+parent to skip cleanly, got %v", marker, err)
		}
		if rep.HasViolations() {
			t.Fatalf("%s: unexpected violations: %+v", marker, rep)
		}
	})

	t.Run("docs/x subdirectory alongside docs/guide.md passes cleanly", func(t *testing.T) {
		ws := t.TempDir()
		runGit := func(args ...string) {
			t.Helper()
			cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
			defer cancel()
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		runGit("init", "-q")
		runGit("config", "user.email", "test@example.com")
		runGit("config", "user.name", "Test")
		if err := os.MkdirAll(filepath.Join(ws, "docs", "x"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "docs", "guide.md"), []byte("# Guide\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "docs", "x", "note.md"), []byte("# Note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit("add", ".")
		runGit("commit", "-q", "-m", "init")
		rep, err := EvaluateLineEndingPreflight(ws, nil)
		if err != nil {
			t.Fatalf("%s: expected docs/x + docs/guide.md to pass cleanly, got %v", marker, err)
		}
		if rep.HasViolations() {
			t.Fatalf("%s: unexpected violations: %+v", marker, rep)
		}
	})

	t.Run("initialized submodule gitlink directory skips cleanly", func(t *testing.T) {
		parent := t.TempDir()
		subSrc := t.TempDir()
		runGit := func(dir string, args ...string) {
			t.Helper()
			cmd, cancel := lineEndingTestCommand(t, 30*time.Second, "git", args...)
			defer cancel()
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
			}
		}
		runGit(subSrc, "init", "-q")
		runGit(subSrc, "config", "user.email", "test@example.com")
		runGit(subSrc, "config", "user.name", "Test")
		if err := os.WriteFile(filepath.Join(subSrc, "sub.md"), []byte("sub\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(subSrc, "add", ".")
		runGit(subSrc, "commit", "-q", "-m", "sub")

		runGit(parent, "init", "-q")
		runGit(parent, "config", "user.email", "test@example.com")
		runGit(parent, "config", "user.name", "Test")
		if err := os.WriteFile(filepath.Join(parent, "root.md"), []byte("root\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(parent, "add", "root.md")
		runGit(parent, "commit", "-q", "-m", "root")
		runGit(parent, "-c", "protocol.file.allow=always", "submodule", "add", subSrc, "vendor/sub")
		runGit(parent, "commit", "-q", "-m", "add submodule")

		rep, err := EvaluateLineEndingPreflight(parent, nil)
		if err != nil {
			t.Fatalf("%s: expected initialized submodule to skip cleanly, got %v", marker, err)
		}
		if rep.HasViolations() {
			t.Fatalf("%s: unexpected violations: %+v", marker, rep)
		}
	})

	t.Run("ancestor-directory swap before leaf Lstat fails closed", func(t *testing.T) {
		ws := t.TempDir()
		extDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "docs", "guide.md"), []byte("safe\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(extDir, "guide.md"), []byte("external\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		docsDir := filepath.Join(ws, "docs")
		origDocs := filepath.Join(ws, "docs-orig")
		swapped := false
		prev := testHookBeforePreflightLeafLstat
		t.Cleanup(func() {
			testHookBeforePreflightLeafLstat = prev
			if swapped {
				_ = os.Remove(docsDir)
				_ = os.Rename(origDocs, docsDir)
			}
		})
		testHookBeforePreflightLeafLstat = func(relPath string) {
			if swapped || relPath != "docs/guide.md" {
				return
			}
			if err := os.Rename(docsDir, origDocs); err != nil {
				return
			}
			if err := os.Symlink(extDir, docsDir); err != nil {
				_ = os.Rename(origDocs, docsDir)
				return
			}
			swapped = true
		}
		_, _, err := readPreflightCandidateFile(ws, "docs/guide.md")
		if !swapped {
			t.Skipf("directory symlink unavailable for swap regression")
		}
		if err == nil || !strings.Contains(err.Error(), "unsafe workspace file") {
			t.Fatalf("%s: expected unsafe workspace file error on ancestor swap, got %v", marker, err)
		}
	})

	t.Run("post-Lstat leaf replacement fails closed without blocking", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(ws, "docs", "guide.md")
		replacement := filepath.Join(ws, "replacement.md")
		if err := os.WriteFile(target, []byte("original\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(replacement, []byte("replaced\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		swapped := false
		prev := testHookAfterPreflightLstat
		t.Cleanup(func() { testHookAfterPreflightLstat = prev })
		testHookAfterPreflightLstat = func(relPath string) {
			if swapped || relPath != "docs/guide.md" {
				return
			}
			_ = os.Remove(target)
			_ = os.Rename(replacement, target)
			swapped = true
		}
		_, _, err := readPreflightCandidateFile(ws, "docs/guide.md")
		if err == nil || !strings.Contains(err.Error(), "unsafe workspace file") {
			t.Fatalf("%s: expected unsafe workspace file error on post-Lstat leaf replacement, got %v", marker, err)
		}

		if runtime.GOOS != "windows" {
			if mkfifoBin, err := exec.LookPath("mkfifo"); err == nil {
				fifoSwapped := false
				_ = os.WriteFile(target, []byte("original\n"), 0o644)
				testHookAfterPreflightLstat = func(relPath string) {
					if fifoSwapped || relPath != "docs/guide.md" {
						return
					}
					_ = os.Remove(target)
					func() {
						cmd, cancel := lineEndingTestCommand(t, 30*time.Second, mkfifoBin, target)
						defer cancel()
						_ = cmd.Run()
					}()
					fifoSwapped = true
				}
				if _, _, err := readPreflightCandidateFile(ws, "docs/guide.md"); err == nil || !strings.Contains(err.Error(), "unsafe workspace file") {
					t.Fatalf("%s: expected unsafe workspace file error on post-Lstat FIFO swap without blocking, got %v", marker, err)
				}
			}
		}
	})
}
