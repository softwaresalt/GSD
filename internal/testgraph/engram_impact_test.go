package testgraph

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/procexec"
)

const (
	engramBindingMarker   = "246.003-T:TestEngramFirstImpactWorkspaceBindingAndOneHop"
	engramSignatureMarker = "246.003-T:TestEngramFirstImpactExpandsForExportedSignature"
	engramFallbackMarker  = "246.003-T:TestEngramFirstImpactFallsBackToTestgraph"
	engramOptionMarker    = "246.003-T:TestEngramFirstImpactRejectsOptionLikeDelta"
)

func TestEngramFirstImpactMarkersAreDistinct(t *testing.T) {
	markers := []string{
		engramBindingMarker,
		engramSignatureMarker,
		engramFallbackMarker,
		engramOptionMarker,
	}
	seen := map[string]bool{}
	for _, marker := range markers {
		if seen[marker] {
			t.Fatalf("duplicate RED marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestEngramFirstImpactWorkspaceBindingAndOneHop(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/engram_binding.go",
		"package api\n\nfunc Value() int { return 1 }\n",
		"package api\n\nfunc Value() int { return 2 }\n",
	)
	fake := installEngramImpactFake(t, root)

	requireEngramImpactRED(t, engramBindingMarker, func() {
		impact, err := NewEngramFirstImpactProvider().ResolveImpact(
			context.Background(),
			root,
			baseOID,
			headOID,
			[]string{"pkg/api/engram_binding.go"},
		)
		if err != nil {
			t.Fatalf("%s: resolve impact: %v", engramBindingMarker, err)
		}
		if impact.Source != "engram" || !impact.SymbolLevelProven {
			t.Fatalf("%s: impact provenance=%#v", engramBindingMarker, impact)
		}
		if !slices.Contains(impact.DirectCallers, "pkg/consumer/consumer.go") {
			t.Fatalf("%s: direct callers=%v", engramBindingMarker, impact.DirectCallers)
		}
		if fake.maxDepth != 1 {
			t.Fatalf("%s: Engram depth=%d, want one hop", engramBindingMarker, fake.maxDepth)
		}
		if !fake.sawWorkspaceStatus {
			t.Fatalf("%s: workspace freshness was not checked", engramBindingMarker)
		}
		if !fake.boundWorkspace {
			t.Fatalf("%s: ENGRAM_WORKSPACE was not force-bound to %q", engramBindingMarker, root)
		}
	})
}

func TestEngramFirstImpactExpandsForExportedSignature(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/exported_signature.go",
		"package api\n\nfunc Value() int { return 1 }\n",
		"package api\n\nfunc Value(seed int) int { return seed }\n",
	)
	fake := installEngramImpactFake(t, root)

	requireEngramImpactRED(t, engramSignatureMarker, func() {
		impact, err := NewEngramFirstImpactProvider().ResolveImpact(
			context.Background(),
			root,
			baseOID,
			headOID,
			[]string{"pkg/api/exported_signature.go"},
		)
		if err != nil {
			t.Fatalf("%s: resolve impact: %v", engramSignatureMarker, err)
		}
		if fake.maxDepth <= 1 {
			t.Fatalf("%s: exported signature change used depth %d", engramSignatureMarker, fake.maxDepth)
		}
		if !slices.Contains(impact.AffectedFiles, "pkg/transitive/transitive.go") {
			t.Fatalf("%s: transitive reverse dependencies missing: %#v", engramSignatureMarker, impact)
		}
	})
}

func TestEngramFirstImpactDetectsUntypedExportChange(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/untyped_export.go",
		"package api\n\nconst Value = 1\n",
		"package api\n\nconst Value = 2\n",
	)
	fake := installEngramImpactFake(t, root)

	impact, err := NewEngramFirstImpactProvider().ResolveImpact(
		context.Background(),
		root,
		baseOID,
		headOID,
		[]string{"pkg/api/untyped_export.go"},
	)
	if err != nil {
		t.Fatalf("resolve impact: %v", err)
	}
	if impact.Source != "engram" || fake.maxDepth <= 1 {
		t.Fatalf("untyped export change did not receive exported-impact expansion: impact=%#v depth=%d", impact, fake.maxDepth)
	}
}

func TestEngramFirstImpactSymmetricallyDetectsRemovedExport(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/removed_export.go",
		"package api\n\nfunc Removed() int { return 1 }\n",
		"package api\n\nfunc Replacement() int { return 2 }\n",
	)

	symbols, exportedChange, err := engramChangedExportedSymbols(
		context.Background(), root, baseOID, headOID, []string{"pkg/api/removed_export.go"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !exportedChange {
		t.Fatal("removed export was not classified as an exported change")
	}
	for _, want := range []string{"Removed", "Replacement"} {
		if !slices.Contains(symbols, want) {
			t.Fatalf("symbols=%v, missing %q", symbols, want)
		}
	}
}

func TestEngramFirstImpactFallsBackWhenRemovedSymbolProofIsIncomplete(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/incomplete_proof.go",
		"package api\n\nfunc Removed() int { return 1 }\n",
		"package api\n\nfunc Replacement() int { return 2 }\n",
	)
	fake := installEngramImpactFake(t, root)
	fake.incompleteSymbols["Removed"] = true

	impact, err := NewEngramFirstImpactProvider().ResolveImpact(
		context.Background(),
		root,
		baseOID,
		headOID,
		[]string{"pkg/api/incomplete_proof.go"},
	)
	if err != nil {
		t.Fatalf("resolve impact: %v", err)
	}
	if impact.Source != "testgraph_fallback" || impact.SymbolLevelProven {
		t.Fatalf("incomplete removed-symbol proof was not conservative: %#v", impact)
	}
	if !slices.Contains(fake.mapSymbols, "Removed") {
		t.Fatalf("removed symbol was never proved: %v", fake.mapSymbols)
	}
}

func TestEngramFirstImpactFallsBackForSameNameInMultipleChangedFiles(t *testing.T) {
	root, baseOID, _ := setupEngramImpactGitFixture(
		t,
		"pkg/api/one.go",
		"package api\n\nfunc Shared() int { return 1 }\n",
		"package api\n\nfunc Shared() int { return 2 }\n",
	)
	writeFile(t, root, "pkg/api/two.go", "package api\n\nfunc Shared() int { return 3 }\n")
	runGitForTest(t, root, "add", "--", "pkg/api/two.go")
	runGitForTest(t, root, "commit", "-m", "add duplicate symbol")
	headOID := strings.TrimSpace(runGitForTest(t, root, "rev-parse", "HEAD^{commit}"))
	fake := installEngramImpactFake(t, root)

	impact, err := NewEngramFirstImpactProvider().ResolveImpact(
		context.Background(),
		root,
		baseOID,
		headOID,
		[]string{"pkg/api/one.go", "pkg/api/two.go"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if impact.Source != "testgraph_fallback" || impact.SymbolLevelProven {
		t.Fatalf("ambiguous same-name symbol proof was admitted: %#v", impact)
	}
	if slices.Contains(fake.mapSymbols, "") {
		t.Fatalf("map-code received an unbound symbol: %v", fake.mapSymbols)
	}
}

func TestEngramFirstImpactFallsBackForReceiverQualifiedMethods(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/methods.go",
		"package api\n\ntype A struct{}\ntype B struct{}\nfunc (*A) Run() int { return 1 }\nfunc (*B) Run() int { return 2 }\n",
		"package api\n\ntype A struct{}\ntype B struct{}\nfunc (*A) Run() int { return 3 }\nfunc (*B) Run() int { return 4 }\n",
	)
	fake := installEngramImpactFake(t, root)

	impact, err := NewEngramFirstImpactProvider().ResolveImpact(
		context.Background(),
		root,
		baseOID,
		headOID,
		[]string{"pkg/api/methods.go"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if impact.Source != "testgraph_fallback" || impact.SymbolLevelProven {
		t.Fatalf("receiver-qualified methods did not conservatively fall back: %#v", impact)
	}
	if fake.calls != 0 {
		t.Fatalf("Engram was queried for receiver-qualified methods: %d calls, symbols=%v", fake.calls, fake.mapSymbols)
	}
}

func TestEngramFirstImpactFallsBackToTestgraph(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/fallback.go",
		"package api\n\nfunc Value() int { return 1 }\n",
		"package api\n\nfunc Value() int { return 2 }\n",
	)
	fake := installEngramImpactFake(t, root)
	fake.unavailable = true

	requireEngramImpactRED(t, engramFallbackMarker, func() {
		impact, err := NewEngramFirstImpactProvider().ResolveImpact(
			context.Background(),
			root,
			baseOID,
			headOID,
			[]string{"pkg/api/fallback.go"},
		)
		if err != nil {
			t.Fatalf("%s: resolve fallback: %v", engramFallbackMarker, err)
		}
		if impact.Source != "testgraph_fallback" || impact.SymbolLevelProven {
			t.Fatalf("%s: fallback provenance=%#v", engramFallbackMarker, impact)
		}
		for _, want := range []string{"pkg/api/fallback.go", "pkg/consumer/consumer.go"} {
			if !slices.Contains(impact.AffectedFiles, want) {
				t.Fatalf("%s: fallback affected files=%v, missing %q", engramFallbackMarker, impact.AffectedFiles, want)
			}
		}
	})
}

func TestEngramFirstImpactRejectsOptionLikeDelta(t *testing.T) {
	root, baseOID, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/option_like.go",
		"package api\n\nfunc Value() int { return 1 }\n",
		"package api\n\nfunc Value() int { return 2 }\n",
	)
	fake := installEngramImpactFake(t, root)

	requireEngramImpactRED(t, engramOptionMarker, func() {
		_, err := NewEngramFirstImpactProvider().ResolveImpact(
			context.Background(),
			root,
			baseOID,
			headOID,
			[]string{"--bad-flag"},
		)
		if err == nil {
			t.Fatalf("%s: option-like delta path accepted", engramOptionMarker)
		}
		if fake.calls != 0 {
			t.Fatalf("%s: subprocess invoked before argument rejection (%d calls)", engramOptionMarker, fake.calls)
		}
	})
}

func requireEngramImpactRED(t *testing.T, marker string, run func()) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("%s: production RED stub: %v", marker, recovered)
		}
	}()
	run()
}

type engramImpactFake struct {
	root               string
	original           func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error)
	calls              int
	maxDepth           int
	sawWorkspaceStatus bool
	boundWorkspace     bool
	unavailable        bool
	incompleteSymbols  map[string]bool
	mapSymbols         []string
}

func installEngramImpactFake(t *testing.T, root string) *engramImpactFake {
	t.Helper()
	original := engramImpactExec
	fake := &engramImpactFake{root: root, original: original, incompleteSymbols: map[string]bool{}}
	engramImpactExec = fake.exec
	t.Cleanup(func() { engramImpactExec = original })
	return fake
}

func (f *engramImpactFake) exec(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
	if len(spec.Argv) == 0 {
		return procexec.ExecResult{}, errors.New("empty argv")
	}
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(spec.Argv[0])), ".exe")
	if base != "engram" {
		return f.original(ctx, spec)
	}

	f.calls++
	f.boundWorkspace = f.boundWorkspace || engramImpactEnvValue(spec.Env, "ENGRAM_WORKSPACE") == f.root
	args := spec.Argv[1:]
	if slices.Contains(args, "workspace-status") {
		f.sawWorkspaceStatus = true
		if f.unavailable {
			return procexec.ExecResult{Stderr: []byte("engram unavailable"), ExitCode: 1}, nil
		}
		return procexec.ExecResult{Stdout: engramImpactRPC(tamedEngramResult{
			Path:      f.root,
			Stale:     false,
			ScanState: "complete",
		})}, nil
	}
	depth := 0
	for index, arg := range args {
		if (arg == "--depth" || arg == "--max-depth") && index+1 < len(args) {
			switch args[index+1] {
			case "1":
				depth = 1
			case "2":
				depth = 2
			case "3":
				depth = 3
			}
		}
	}
	symbol := ""
	for index, arg := range args {
		if arg == "--" && index+1 < len(args) {
			symbol = args[index+1]
		}
	}
	if slices.Contains(args, "map-code") {
		f.mapSymbols = append(f.mapSymbols, symbol)
	}
	if depth > f.maxDepth {
		f.maxDepth = depth
	}
	if f.incompleteSymbols[symbol] {
		return procexec.ExecResult{Stdout: engramImpactRPC(map[string]any{
			"source":              "engram",
			"symbol_level_proven": false,
		})}, nil
	}
	if slices.Contains(args, "query-graph") {
		return procexec.ExecResult{Stdout: engramImpactRPC(map[string]any{
			"nodes": []map[string]string{{
				"id":        "file:pkg/consumer/consumer.go",
				"name":      "consumer",
				"file_path": "pkg/consumer/consumer.go",
			}},
			"edges": []map[string]string{{
				"from": "file:pkg/consumer/consumer.go",
				"to":   "symbol:" + symbol,
				"type": "calls",
			}},
		})}, nil
	}
	changedPath := "pkg/api/engram_binding.go"
	gitSpec := procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "--no-optional-locks", "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"},
		Dir:            f.root,
		Env:            sanitizedEngramEnvironment(f.root),
		MaxOutputBytes: 64 << 10,
		WorkspaceRoot:  f.root,
	}
	if changed, err := f.original(ctx, gitSpec); err == nil && changed.ExitCode == 0 {
		for _, name := range strings.Split(strings.TrimSpace(string(changed.Stdout)), "\n") {
			if strings.HasSuffix(name, ".go") && strings.HasPrefix(name, "pkg/api/") {
				changedPath = filepath.ToSlash(strings.TrimSpace(name))
				break
			}
		}
	}
	return procexec.ExecResult{Stdout: engramImpactRPC(map[string]any{
		"source":              "engram",
		"symbol_level_proven": true,
		"root": map[string]string{
			"id":        "symbol:" + symbol,
			"name":      symbol,
			"file_path": changedPath,
		},
		"direct_callers": []string{
			"pkg/consumer/consumer.go",
		},
		"affected_files": []string{
			"pkg/api/engram_binding.go",
			"pkg/api/exported_signature.go",
			"pkg/consumer/consumer.go",
			"pkg/transitive/transitive.go",
		},
		"edges": []map[string]string{{
			"from": "pkg/consumer/consumer.go",
			"to":   "pkg/api",
			"kind": "calls",
		}},
		"symbols": []map[string]string{},
	})}, nil
}

type tamedEngramResult struct {
	Path      string `json:"path"`
	Stale     bool   `json:"stale_files"`
	ScanState string `json:"scan_state"`
}

func engramImpactRPC(result any) []byte {
	raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "result": result})
	if err != nil {
		panic(err)
	}
	return raw
}

func engramImpactEnvValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(strings.ToUpper(entry), strings.ToUpper(prefix)) {
			return entry[len(prefix):]
		}
	}
	return ""
}

func setupEngramImpactGitFixture(
	t *testing.T,
	changedPath string,
	baseBody string,
	headBody string,
) (root, baseOID, headOID string) {
	t.Helper()
	root = t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/impact\n\ngo 1.24.0\n")
	writeFile(t, root, changedPath, baseBody)
	writeFile(t, root, "pkg/consumer/consumer.go", "package consumer\n\nimport \"example.com/impact/pkg/api\"\n\nfunc Use() int { return api.Value() }\n")
	writeFile(t, root, "pkg/transitive/transitive.go", "package transitive\n\nimport \"example.com/impact/pkg/consumer\"\n\nfunc Use() int { return consumer.Use() }\n")
	runGitForTest(t, root, "init", "-b", "main")
	runGitForTest(t, root, "config", "user.email", "engram-impact@example.invalid")
	runGitForTest(t, root, "config", "user.name", "Engram Impact Test")
	runGitForTest(t, root, "add", ".")
	runGitForTest(t, root, "commit", "-m", "base")
	baseOID = strings.TrimSpace(runGitForTest(t, root, "rev-parse", "HEAD^{commit}"))

	writeFile(t, root, changedPath, headBody)
	runGitForTest(t, root, "add", "--", changedPath)
	runGitForTest(t, root, "commit", "-m", "head")
	headOID = strings.TrimSpace(runGitForTest(t, root, "rev-parse", "HEAD^{commit}"))
	return root, baseOID, headOID
}

func TestEngramImpactFixtureIsCommitted(t *testing.T) {
	root, _, headOID := setupEngramImpactGitFixture(
		t,
		"pkg/api/fixture.go",
		"package api\n\nfunc Value() int { return 1 }\n",
		"package api\n\nfunc Value() int { return 2 }\n",
	)
	got := strings.TrimSpace(runGitForTest(t, root, "rev-parse", "HEAD^{commit}"))
	if got != headOID {
		t.Fatalf("fixture HEAD=%q, want %q", got, headOID)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
}
