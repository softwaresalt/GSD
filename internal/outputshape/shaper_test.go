package outputshape

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const redPrefix = "241.003-T:"

var rosterTests = []string{
	"TestEstimateTokensUsesUTF8Bytes",
	"TestFoldSearchRoundTripAndAmbiguity",
	"TestUnfoldSearchLeavesUnownedText",
	"TestFoldPathsRoundTripAndRefusal",
	"TestUnfoldPathsLeavesUnownedText",
	"TestFoldGoTestCollapsesPassingOutput",
	"TestFoldGoTestPreservesFailureBlocks",
	"TestFoldGoTestFlushesUnresolvedBlocks",
	"TestFoldGoTestClipsFailureAnchorsBeforeCap",
	"TestShapePureExplicitBypasses",
	"TestOutputShaperNeverExpandsAndCapsTokens",
	"TestOutputShaperClampsMaxTokens",
	"TestOutputShaperRetainsGoTestFailureLoci",
	"TestShapeSpillOnTruncationOnly",
	"TestShapeSpillEligibilityAndPointerlessFallback",
	"TestShapeSpillRejectsMissingOrAmbiguousRoots",
	"TestShapeSpillUsesOExclusiveCommit",
	"TestShapeSpillEnforcesFileAndByteQuota",
	"TestShapeExistingMatchingSpillParticipatesInQuota",
	"TestShapeSpillRejectsInsecureExistingPermissions",
	"TestOpenPinnedDirectorySurvivesNameSwap",
}

func TestRosterMarkersDistinct(t *testing.T) {
	seen := make(map[string]struct{}, len(rosterTests))
	for _, name := range rosterTests {
		marker := redPrefix + name
		if _, ok := seen[marker]; ok {
			t.Fatalf("duplicate roster marker %q", marker)
		}
		seen[marker] = struct{}{}
	}
}

func runRoster(t *testing.T, fn func(*testing.T)) {
	t.Helper()
	marker := redPrefix + t.Name()
	setHarnessREDMarker(marker)
	defer func() {
		setHarnessREDMarker("")
		recovered := recover()
		if recovered == nil {
			return
		}
		if got := fmt.Sprint(recovered); got != marker {
			t.Fatalf("%s: production stub emitted wrong marker %q", marker, got)
		}
		t.Errorf("%s: production stub is still unimplemented", marker)
	}()
	fn(t)
}

func TestEstimateTokensUsesUTF8Bytes(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		for _, tc := range []struct {
			text string
			want int
		}{
			{"", 0},
			{"a", 1},
			{"abcd", 1},
			{"abcde", 2},
			{"é", 1},
			{"世界", 2},
		} {
			if got := EstimateTokens(tc.text); got != tc.want {
				t.Fatalf("EstimateTokens(%q) = %d, want %d", tc.text, got, tc.want)
			}
		}
	})
}

func TestFoldSearchRoundTripAndAmbiguity(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := strings.Join([]string{
			"internal/a.go:12:alpha",
			"internal/a.go-13-beta",
			"notice: unrelated",
			"internal/a.go:14:gamma",
			"internal/ab.go:2:delta",
		}, "\n") + "\n"
		folded, ok := FoldSearch(raw)
		if !ok {
			t.Fatalf("FoldSearch() refused a foldable multi-line group (%d bytes)", len(raw))
		}
		if folded == raw || len(folded) >= len(raw) {
			t.Fatalf("FoldSearch() did not compact input: raw=%d folded=%d", len(raw), len(folded))
		}
		if !strings.HasPrefix(folded, foldSearchHeader) {
			t.Fatalf("FoldSearch() result is not self-identifying: %q", folded)
		}
		if strings.ContainsAny(folded, "\x1d\x1e\x1f") {
			t.Fatalf("FoldSearch() emitted non-readable framing: %q", folded)
		}
		if got := UnfoldSearch(folded); got != raw {
			t.Fatalf("UnfoldSearch(FoldSearch(raw)) mismatch:\n got %q\nwant %q", got, raw)
		}

		ambiguous := "  12: already ambiguous\ninternal/a.go:1:owned\ninternal/a.go:2:owned\n"
		if folded, ok := FoldSearch(ambiguous); ok || folded != "" {
			t.Fatalf("FoldSearch() = (%q, %t), want refusal", folded, ok)
		}
		for _, unchanged := range []string{
			" １２: full-width digits\n",
			"internal/a.go:1:single\n",
			"internal/a.go:1:one  with suspect spacing\ninternal/a.go:2:two  with suspect spacing\n",
		} {
			if folded, ok := FoldSearch(unchanged); ok || folded != "" {
				t.Fatalf("FoldSearch(%q) = (%q, %t), want refusal", unchanged, folded, ok)
			}
		}
	})
}

func TestUnfoldSearchLeavesUnownedText(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		unowned := "notice: no fold follows\n  twelve: words\n"
		if got := UnfoldSearch(unowned); got != unowned {
			t.Fatalf("UnfoldSearch(unowned) = %q, want %q", got, unowned)
		}
	})
}

func TestFoldPathsRoundTripAndRefusal(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := "internal/outputshape/shaper.go\ninternal/outputshape/shaper_test.go\ninternal/outputshape/fixture.txt\n[3 items]\n"
		folded, ok := FoldPaths(raw)
		if !ok {
			t.Fatal("FoldPaths() refused a foldable path list")
		}
		if folded == raw || len(folded) >= len(raw) {
			t.Fatalf("FoldPaths() did not compact input: raw=%d folded=%d", len(raw), len(folded))
		}
		if !strings.HasPrefix(folded, foldPathsHeader) {
			t.Fatalf("FoldPaths() result is not self-identifying: %q", folded)
		}
		if strings.ContainsAny(folded, "\x1d\x1e\x1f") {
			t.Fatalf("FoldPaths() emitted non-readable framing: %q", folded)
		}
		if got := UnfoldPaths(folded); got != raw {
			t.Fatalf("UnfoldPaths(FoldPaths(raw)) mismatch:\n got %q\nwant %q", got, raw)
		}
		for _, refused := range []string{
			"one/path\nsecond/path\n",
			"a/b\n\nc/d\ne/f\n",
			".\na/b\nc/d\n",
			"a/b\nnot-a-path\nc/d\n",
		} {
			if folded, ok := FoldPaths(refused); ok || folded != "" {
				t.Fatalf("FoldPaths(%q) = (%q, %t), want refusal", refused, folded, ok)
			}
		}
	})
}

func TestUnfoldPathsLeavesUnownedText(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		unowned := "[path notice]\nplain text\n"
		if got := UnfoldPaths(unowned); got != unowned {
			t.Fatalf("UnfoldPaths(unowned) = %q, want %q", got, unowned)
		}
	})
}

func TestFoldGoTestCollapsesPassingOutput(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := strings.Join([]string{
			"=== RUN   TestAlpha",
			"=== PAUSE TestAlpha",
			"=== CONT  TestAlpha",
			"--- PASS: TestAlpha (0.00s)",
			"ok  \tgithub.com/softwaresalt/GSD/internal/a\t0.012s",
			"?   \tgithub.com/softwaresalt/GSD/internal/b\t[no test files]",
			"ok  \tgithub.com/softwaresalt/GSD/internal/c\t0.005s",
		}, "\n") + "\n"
		folded, ok := FoldGoTest(raw)
		if !ok {
			t.Fatal("FoldGoTest() did not recognize passing Go test output")
		}
		const want = "ok 2 packages (1 [no test files])"
		if folded != want {
			t.Fatalf("FoldGoTest() = %q, want %q", folded, want)
		}
	})
}

func TestFoldGoTestPreservesFailureBlocks(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := strings.Join([]string{
			"=== RUN   TestPass",
			"--- PASS: TestPass (0.00s)",
			"=== RUN   TestBroken",
			"    shaper_test.go:41: expected compact output",
			"--- FAIL: TestBroken (0.01s)",
			"FAIL\tgithub.com/softwaresalt/GSD/internal/outputshape\t0.02s",
			"internal/other.go:9:2: undefined: thing",
		}, "\n") + "\n"
		folded, ok := FoldGoTest(raw)
		if !ok {
			t.Fatal("FoldGoTest() did not recognize mixed Go test output")
		}
		for _, required := range []string{
			"TestBroken",
			"shaper_test.go:41: expected compact output",
			"--- FAIL: TestBroken",
			"FAIL\tgithub.com/softwaresalt/GSD/internal/outputshape",
			"internal/other.go:9:2: undefined: thing",
		} {
			if !strings.Contains(folded, required) {
				t.Errorf("FoldGoTest() lost %q from failure locus:\n%s", required, folded)
			}
		}
	})
}

func TestFoldGoTestFlushesUnresolvedBlocks(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		flushers := []string{
			"panic: fixture panic",
			"WARNING: DATA RACE",
			"FAIL\tgithub.com/softwaresalt/GSD/pkg\t0.01s",
			"FAIL",
		}
		for _, flusher := range flushers {
			raw := "=== RUN   TestHangs\n    buffered diagnostic " + flusher + "\n" + flusher + "\n"
			folded, ok := FoldGoTest(raw)
			if !ok {
				t.Fatalf("FoldGoTest() refused %q flush", flusher)
			}
			if !strings.Contains(folded, "buffered diagnostic") || !strings.Contains(folded, flusher) {
				t.Fatalf("FoldGoTest() lost unresolved === RUN block for %q:\n%s", flusher, folded)
			}
		}
		eof := "=== RUN   TestEOF\n    final buffered line\n"
		folded, ok := FoldGoTest(eof)
		if !ok || !strings.Contains(folded, "final buffered line") {
			t.Fatalf("FoldGoTest(EOF) = (%q, %t), want buffered line", folded, ok)
		}
	})
}

func TestFoldGoTestClipsFailureAnchorsBeforeCap(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		anchor := "--- FAIL: TestUnicode (" + strings.Repeat("界", 200) + ") (0.01s)"
		raw := "=== RUN   TestUnicode\n" + anchor + "\nFAIL\tgithub.com/softwaresalt/GSD/internal/outputshape\t0.02s\n"
		folded, ok := FoldGoTest(raw)
		if !ok {
			t.Fatal("FoldGoTest() refused a failing Go test")
		}
		found := false
		for _, line := range strings.Split(folded, "\n") {
			if strings.HasPrefix(line, "--- FAIL:") {
				found = true
				if len(line) > 240 || !utf8.ValidString(line) {
					t.Fatalf("FoldGoTest() failure anchor is not clipped UTF-8: %d bytes, valid=%t", len(line), utf8.ValidString(line))
				}
			}
		}
		if !found {
			t.Fatalf("FoldGoTest() omitted failure anchor: %q", folded)
		}
	})
}

func TestShapePureExplicitBypasses(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		invalidUTF8 := string([]byte{0xff, 0xfe, 'x'})
		cases := []struct {
			name string
			raw  string
			opts Options
		}{
			{"invalid UTF-8", invalidUTF8, Options{}},
			{"empty", "", Options{}},
			{"error prefix", "Error: operator-visible failure", Options{}},
			{"exact read", strings.Repeat("x", 20000), Options{ExactRead: true}},
		}
		for _, tc := range cases {
			got := ShapePure(tc.raw, tc.opts)
			if !got.Bypassed || got.Shaped != tc.raw || got.Folded || got.Truncated || got.SpillPath != "" || got.SpillErr != nil {
				t.Errorf("%s: ShapePure() bypass result = %#v", tc.name, got)
			}
		}
	})
}

func TestOutputShaperNeverExpandsAndCapsTokens(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		inputs := []struct {
			kind ToolKind
			raw  string
		}{
			{ToolKindUnknown, "short"},
			{ToolKindSearch, "internal/a.go:1:first\ninternal/a.go:2:second\ninternal/a.go:3:third\n"},
			{ToolKindPaths, "internal/a/one.go\ninternal/a/two.go\ninternal/a/three.go\ninternal/a/four.go\n"},
			{ToolKindGoTest, "ok  \tgithub.com/softwaresalt/GSD/a\t0.01s\nok  \tgithub.com/softwaresalt/GSD/b\t0.02s\n"},
			{ToolKindUnknown, strings.Repeat("\\\"line\n", 5000)},
			{ToolKindUnknown, strings.Repeat("0123456789", 2000)},
		}
		for _, maxTokens := range []int{1, 8, 64, 1024, DefaultMaxTokens} {
			for _, input := range inputs {
				opts := Options{Kind: input.kind, MaxTokens: maxTokens}
				got := ShapePure(input.raw, opts)
				if got.Bypassed {
					t.Errorf("kind=%s cap=%d unexpectedly bypassed", input.kind, maxTokens)
					continue
				}
				if len(got.Shaped) > len(input.raw) {
					t.Errorf("kind=%s cap=%d expanded bytes: got %d raw %d", input.kind, maxTokens, len(got.Shaped), len(input.raw))
				}
				if jsonEscapedByteLen(got.Shaped) > jsonEscapedByteLen(input.raw) {
					t.Errorf("kind=%s cap=%d expanded JSON bytes", input.kind, maxTokens)
				}
				if tokens := EstimateTokens(got.Shaped); tokens > maxTokens {
					t.Errorf("kind=%s cap=%d shaped tokens=%d", input.kind, maxTokens, tokens)
				}
				if !utf8.ValidString(got.Shaped) {
					t.Errorf("kind=%s cap=%d returned invalid UTF-8", input.kind, maxTokens)
				}
			}
		}
	})
}

func TestOutputShaperClampsMaxTokens(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := strings.Repeat("x", (HardMaxTokens+5)*4)
		for _, configured := range []int{-100, 0, HardMaxTokens + 1, HardMaxTokens + 1000} {
			got := ShapePure(raw, Options{MaxTokens: configured})
			if got.Bypassed {
				t.Fatalf("MaxTokens=%d unexpectedly bypassed", configured)
			}
			if tokens := EstimateTokens(got.Shaped); tokens > HardMaxTokens {
				t.Fatalf("MaxTokens=%d shaped tokens=%d, want <= %d", configured, tokens, HardMaxTokens)
			}
		}
	})
}

func TestOutputShaperRetainsGoTestFailureLoci(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		longAnchor := "--- FAIL: TestLong (" + strings.Repeat("x", 800) + ") (0.10s)"
		raw := "=== RUN   TestLong\n" +
			longAnchor + "\n" +
			"    internal/outputshape/shaper_test.go:999: " + strings.Repeat("failure detail ", 1000) + "\n" +
			"FAIL\tgithub.com/softwaresalt/GSD/internal/outputshape\t0.11s\n" +
			strings.Repeat("noise\n", 5000)
		got := ShapePure(raw, Options{Kind: ToolKindGoTest, MaxTokens: 240})
		if got.Bypassed {
			t.Fatal("ShapePure() bypassed valid Go test output")
		}
		if EstimateTokens(got.Shaped) > 240 {
			t.Fatalf("ShapePure() tokens=%d, want <= 240", EstimateTokens(got.Shaped))
		}
		for _, anchor := range []string{"--- FAIL: TestLong", "FAIL\tgithub.com/softwaresalt/GSD/internal/outputshape"} {
			if !strings.Contains(got.Shaped, anchor) {
				t.Errorf("ShapePure() lost failure anchor %q:\n%s", anchor, got.Shaped)
			}
		}
		for _, line := range strings.Split(got.Shaped, "\n") {
			if strings.Contains(line, "--- FAIL:") && len(line) > 240 {
				t.Errorf("failure anchor line length=%d, want <= 240", len(line))
			}
		}
	})
}

func TestShapePureReportsOmissionAndReservesFooterForFailureAnchors(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := "=== RUN   TestBroken\n" +
			"--- FAIL: TestBroken (0.01s)\n" +
			"FAIL\tgithub.com/softwaresalt/GSD/internal/outputshape\t0.01s\n" +
			strings.Repeat("diagnostic noise\n", 1000)
		got := ShapePure(raw, Options{Kind: ToolKindGoTest, MaxTokens: 32})
		if !got.Truncated {
			t.Fatal("ShapePure() did not report truncation")
		}
		if EstimateTokens(got.Shaped) > 32 || len(got.Shaped) >= len(raw) {
			t.Fatalf("ShapePure() violated output cap: tokens=%d bytes=%d/%d", EstimateTokens(got.Shaped), len(got.Shaped), len(raw))
		}
		for _, required := range []string{
			"--- FAIL: TestBroken",
			"FAIL\tgithub.com/softwaresalt/GSD/internal/outputshape",
			"[... lines omitted (",
		} {
			if !strings.Contains(got.Shaped, required) {
				t.Errorf("ShapePure() lost %q after reserving omission footer:\n%s", required, got.Shaped)
			}
		}
	})
}

func TestShapePointerlessTruncationIncludesOmissionNotice(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		raw := strings.Repeat("spill data\n", 2000)
		got := Shape(raw, Options{MaxTokens: 64, DisableSpill: true})
		if got.SpillPath != "" || got.SpillErr != nil || !got.Truncated {
			t.Fatalf("Shape() pointerless result = %#v", got)
		}
		if !strings.Contains(got.Shaped, "[... lines omitted (") {
			t.Fatalf("Shape() omitted truncation notice: %q", got.Shaped)
		}
		if strings.Contains(got.Shaped, "full output:") {
			t.Fatalf("Shape() published a pointer while spill was disabled: %q", got.Shaped)
		}
	})
}

func TestShapeSpillOnTruncationOnly(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		workspace := newShapeWorkspace(t)
		small := strings.Repeat("a", 100)
		smallResult := Shape(small, Options{WorkspaceRoot: workspace, MaxTokens: 200})
		if smallResult.SpillPath != "" || smallResult.SpillErr != nil || smallResult.Truncated {
			t.Fatalf("small Shape() unexpectedly spilled: %#v", smallResult)
		}
		if entries := readSpillEntries(t, workspace); len(entries) != 0 {
			t.Fatalf("small Shape() created %d spill files", len(entries))
		}

		raw := strings.Repeat("full output\n", 2000)
		got := Shape(raw, Options{WorkspaceRoot: workspace, MaxTokens: 64})
		sum := sha256.Sum256([]byte(raw))
		leaf := hex.EncodeToString(sum[:]) + ".log"
		wantPath := filepath.ToSlash(filepath.Join(".gsd", "runtime", "logs", leaf))
		if got.SpillPath != wantPath || got.SpillErr != nil || !got.Truncated {
			t.Fatalf("Shape() spill result = %#v (spill error: %v), want path %q", got, got.SpillErr, wantPath)
		}
		if !strings.Contains(got.Shaped, "; full output: "+wantPath) {
			t.Fatalf("Shape() omitted reachable spill pointer: %q", got.Shaped)
		}
		persisted, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(wantPath)))
		if err != nil {
			t.Fatalf("read spill: %v", err)
		}
		if !reflect.DeepEqual(persisted, []byte(raw)) {
			t.Fatal("persisted spill differs from raw output")
		}
	})
}

func TestShapeSpillEligibilityAndPointerlessFallback(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		workspace := newShapeWorkspace(t)
		raw := strings.Repeat("spill data\n", 2000)
		for _, opts := range []Options{
			{Kind: ToolKindUnknown, MaxTokens: 32, DisableSpill: true, WorkspaceRoot: workspace},
			{Kind: ToolKindUnknown, MaxTokens: 32, WorkspaceRoot: ""},
		} {
			got := Shape(raw, opts)
			if got.SpillPath != "" {
				t.Fatalf("ineligible Shape(%+v) published spill path %q", opts, got.SpillPath)
			}
			if strings.Contains(got.Shaped, "full output:") {
				t.Fatalf("ineligible Shape(%+v) published pointer in %q", opts, got.Shaped)
			}
		}
		tooLarge := strings.Repeat("z", MaxSpillBytes+1)
		got := Shape(tooLarge, Options{WorkspaceRoot: workspace, MaxTokens: 32})
		if got.SpillPath != "" || strings.Contains(got.Shaped, "full output:") {
			t.Fatalf("oversized Shape() published spill path %q", got.SpillPath)
		}
		if EstimateTokens(got.Shaped) > 32 {
			t.Fatalf("oversized Shape() tokens=%d, want <= 32", EstimateTokens(got.Shaped))
		}
	})
}

func TestShapeSpillRejectsMissingOrAmbiguousRoots(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		parent := t.TempDir()
		missingGSD := filepath.Join(parent, "uninitialized")
		if err := os.MkdirAll(missingGSD, 0o700); err != nil {
			t.Fatalf("mkdir workspace: %v", err)
		}
		roots := []string{
			missingGSD,
			"\x00bad",
			`\\server\share\workspace`,
			`//server/share/workspace`,
		}
		if runtime.GOOS == "windows" {
			roots = append(roots, `C:drive-relative`)
		}
		raw := strings.Repeat("raw\n", 5000)
		for _, root := range roots {
			got := Shape(raw, Options{WorkspaceRoot: root, MaxTokens: 32})
			if got.SpillPath != "" || got.SpillErr == nil {
				t.Errorf("Shape(root=%q) = %#v, want pointer-free spill error", root, got)
			}
			if strings.Contains(got.Shaped, "full output:") {
				t.Errorf("Shape(root=%q) published phantom pointer %q", root, got.Shaped)
			}
		}
	})
}

func TestShapeSpillUsesOExclusiveCommit(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		workspace := newShapeWorkspace(t)
		raw := strings.Repeat("exclusive payload\n", 1000)
		sum := sha256.Sum256([]byte(raw))
		leaf := hex.EncodeToString(sum[:]) + ".log"
		dir := filepath.Join(workspace, ".gsd", "runtime", "logs")
		path := filepath.Join(dir, leaf)
		const existing = "attacker-controlled conflicting bytes"
		if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
			t.Fatalf("pre-create spill: %v", err)
		}
		got := Shape(raw, Options{WorkspaceRoot: workspace, MaxTokens: 32})
		if got.SpillPath != "" || got.SpillErr == nil {
			t.Fatalf("conflicting existing spill = %#v, want O_EXCL failure", got)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read conflicting spill: %v", err)
		}
		if string(after) != existing {
			t.Fatalf("Shape() overwrote O_EXCL conflict: %q", after)
		}
	})
}

func TestShapeSpillEnforcesFileAndByteQuota(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		workspace := newShapeWorkspace(t)
		logs := filepath.Join(workspace, ".gsd", "runtime", "logs")
		now := time.Now()
		for i := 0; i < MaxSpillFiles; i++ {
			name := fmt.Sprintf("old-%03d.log", i)
			path := filepath.Join(logs, name)
			if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
				t.Fatalf("write quota fixture: %v", err)
			}
			stamp := now.Add(time.Duration(i-MaxSpillFiles) * time.Minute)
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatalf("chtimes quota fixture: %v", err)
			}
		}
		oversized := strings.Repeat("quota\n", 1000)
		got := Shape(oversized, Options{WorkspaceRoot: workspace, MaxTokens: 32})
		if got.SpillErr != nil || got.SpillPath == "" {
			t.Fatalf("file-quota Shape() = %#v (spill error: %v), want successful eviction", got, got.SpillErr)
		}
		entries := readSpillEntries(t, workspace)
		if len(entries) > MaxSpillFiles {
			t.Fatalf("spill files=%d, want <= %d", len(entries), MaxSpillFiles)
		}

		second := t.TempDir()
		for _, dir := range []string{filepath.Join(second, ".gsd"), filepath.Join(second, ".gsd", "runtime"), filepath.Join(second, ".gsd", "runtime", "logs")} {
			if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
				t.Fatalf("mkdir %s: %v", dir, err)
			}
		}
		largeLog := filepath.Join(second, ".gsd", "runtime", "logs", "large.log")
		f, err := os.OpenFile(largeLog, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatalf("create sparse quota fixture: %v", err)
		}
		if err := f.Truncate(MaxTotalSpillBytes); err != nil {
			_ = f.Close()
			t.Fatalf("truncate quota fixture: %v", err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("close quota fixture: %v", err)
		}
		byteQuotaResult := Shape(strings.Repeat("new spill\n", 1000), Options{WorkspaceRoot: second, MaxTokens: 32})
		if byteQuotaResult.SpillErr != nil || byteQuotaResult.SpillPath == "" {
			t.Fatalf("byte-quota Shape() = %#v (spill error: %v), want successful eviction", byteQuotaResult, byteQuotaResult.SpillErr)
		}
		var total int64
		for _, entry := range readSpillEntries(t, second) {
			info, err := entry.Info()
			if err != nil {
				t.Fatalf("stat spill quota entry: %v", err)
			}
			total += info.Size()
		}
		if total > MaxTotalSpillBytes {
			t.Fatalf("spill bytes=%d, want <= %d", total, MaxTotalSpillBytes)
		}
	})
}

func TestShapeExistingMatchingSpillParticipatesInQuota(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		workspace := newShapeWorkspace(t)
		logs := filepath.Join(workspace, ".gsd", "runtime", "logs")
		raw := strings.Repeat("deduplicated spill\n", 1000)
		sum := sha256.Sum256([]byte(raw))
		leaf := hex.EncodeToString(sum[:]) + ".log"
		if err := os.WriteFile(filepath.Join(logs, leaf), []byte(raw), 0o600); err != nil {
			t.Fatalf("write matching spill: %v", err)
		}
		now := time.Now()
		for i := 0; i < MaxSpillFiles; i++ {
			path := filepath.Join(logs, fmt.Sprintf("quota-%03d.log", i))
			if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
				t.Fatalf("write quota fixture: %v", err)
			}
			stamp := now.Add(time.Duration(i-MaxSpillFiles) * time.Minute)
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatalf("chtimes quota fixture: %v", err)
			}
		}

		got := Shape(raw, Options{WorkspaceRoot: workspace, MaxTokens: 32})
		if got.SpillErr != nil || got.SpillPath == "" {
			t.Fatalf("matching-spill Shape() = %#v (spill error: %v)", got, got.SpillErr)
		}
		entries := readSpillEntries(t, workspace)
		if len(entries) != MaxSpillFiles {
			t.Fatalf("spill files=%d, want %d including existing match", len(entries), MaxSpillFiles)
		}
		if _, err := os.Stat(filepath.Join(logs, leaf)); err != nil {
			t.Fatalf("matching spill was evicted: %v", err)
		}
	})
}

func TestShapeSpillRejectsInsecureExistingPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows os.FileMode cannot represent POSIX 0600 versus 0644")
	}
	runRoster(t, func(t *testing.T) {
		workspace := newShapeWorkspace(t)
		raw := strings.Repeat("permission-sensitive spill\n", 1000)
		sum := sha256.Sum256([]byte(raw))
		leaf := hex.EncodeToString(sum[:]) + ".log"
		path := filepath.Join(workspace, ".gsd", "runtime", "logs", leaf)
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatalf("write matching spill: %v", err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatalf("weaken matching spill permissions: %v", err)
		}

		got := Shape(raw, Options{WorkspaceRoot: workspace, MaxTokens: 32})
		if got.SpillPath != "" || got.SpillErr == nil {
			t.Fatalf("insecure matching spill = %#v, want rejection", got)
		}
	})
}

func TestOpenPinnedDirectorySurvivesNameSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an open directory is not portable on Windows")
	}
	parentPath := t.TempDir()
	originalPath := filepath.Join(parentPath, "target")
	replacementPath := filepath.Join(parentPath, "replacement")
	if err := os.Mkdir(originalPath, 0o700); err != nil {
		t.Fatalf("mkdir original: %v", err)
	}
	parent, err := os.OpenRoot(parentPath)
	if err != nil {
		t.Fatalf("open parent root: %v", err)
	}
	defer func() { _ = parent.Close() }()
	pinned, err := openPinnedDirectory(parent, "target", false)
	if err != nil {
		t.Fatalf("pin target: %v", err)
	}
	defer func() { _ = pinned.Close() }()
	renamedPath := originalPath + "-renamed"
	if err := os.Rename(originalPath, renamedPath); err != nil {
		t.Fatalf("rename original: %v", err)
	}
	if err := os.Mkdir(replacementPath, 0o700); err != nil {
		t.Fatalf("mkdir replacement staging path: %v", err)
	}
	if err := os.Rename(replacementPath, originalPath); err != nil {
		t.Fatalf("install replacement: %v", err)
	}
	file, err := pinned.OpenFile("pinned.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("create through pinned root: %v", err)
	}
	if _, err := file.WriteString("pinned"); err != nil {
		_ = file.Close()
		t.Fatalf("write through pinned root: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close pinned file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(renamedPath, "pinned.log")); err != nil {
		t.Fatalf("pinned write did not reach original directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(originalPath, "pinned.log")); !os.IsNotExist(err) {
		t.Fatalf("pinned write reached replacement path: %v", err)
	}
}

func TestVerifySpillReachableRejectsAncestorSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an open ancestor is not portable on Windows")
	}
	workspace := newShapeWorkspace(t)
	raw := "reachability payload"
	relative := spillRelativePath(raw)
	path := filepath.Join(workspace, filepath.FromSlash(relative))
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write spill: %v", err)
	}
	expected, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat spill: %v", err)
	}
	original := filepath.Join(workspace, ".gsd")
	renamed := original + "-detached"
	if err := os.Rename(original, renamed); err != nil {
		t.Fatalf("rename .gsd: %v", err)
	}
	if err := os.Mkdir(original, 0o700); err != nil {
		t.Fatalf("mkdir replacement .gsd: %v", err)
	}
	for _, dir := range []string{filepath.Join(original, "runtime"), filepath.Join(original, "runtime", "logs")} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatalf("mkdir replacement %s: %v", dir, err)
		}
	}
	if err := verifySpillReachable(workspace, relative, raw, expected); err == nil {
		t.Fatal("verifySpillReachable() accepted a detached ancestor")
	}
}

func TestVerifyExistingSpillRevalidatesDigestIdentity(t *testing.T) {
	workspace := newShapeWorkspace(t)
	logs := filepath.Join(workspace, ".gsd", "runtime", "logs")
	root, err := os.OpenRoot(logs)
	if err != nil {
		t.Fatalf("open logs root: %v", err)
	}
	defer func() { _ = root.Close() }()

	raw := "same-length but wrong digest"
	leaf := filepath.Base(filepath.FromSlash(spillRelativePath(raw)))
	path := filepath.Join(logs, leaf)
	payload := strings.Repeat("x", len(raw))
	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		t.Fatalf("write conflicting spill: %v", err)
	}
	if _, err := verifyExistingSpill(root, leaf, raw); err == nil {
		t.Fatal("verifyExistingSpill() accepted equal-length content with the wrong digest")
	}
}

func newShapeWorkspace(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	for _, dir := range []string{
		filepath.Join(workspace, ".gsd"),
		filepath.Join(workspace, ".gsd", "runtime"),
		filepath.Join(workspace, ".gsd", "runtime", "logs"),
	} {
		if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	return workspace
}

func readSpillEntries(t *testing.T, workspace string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(workspace, ".gsd", "runtime", "logs"))
	if err != nil {
		t.Fatalf("read spills: %v", err)
	}
	return entries
}

func jsonEscapedByteLen(value string) int {
	length := 0
	for _, r := range value {
		switch {
		case r == '\\', r == '"':
			length += 2
		case r == '\n':
			length += 2
		case r == '\r':
			length += 2
		case r == '\t':
			length += 2
		case r < 0x20:
			length += 6
		default:
			length += len(string(r))
		}
	}
	return length
}
