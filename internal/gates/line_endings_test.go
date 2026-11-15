package gates

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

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
	cmd := exec.Command("git", append([]string{"check-attr", "-z", "eol", "--"}, uniquePaths...)...)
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
		cmd := exec.Command("git", args...)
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
	cmd := exec.Command("git", "init", "-q")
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
	cmd := exec.Command("git", "init", "-q")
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
