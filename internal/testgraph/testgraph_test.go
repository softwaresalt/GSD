package testgraph

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func setupGoWorkspaceFixture(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	writeFile(t, ws, "go.mod", "module example.com/demo\n\ngo 1.24.0\n")

	// pkg/a: leaf package
	writeFile(t, ws, "pkg/a/a.go", "package a\n\nfunc ValueA() int { return 1 }\n")
	writeFile(t, ws, "pkg/a/a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestValueA(t *testing.T) {\n\tif ValueA() != 1 { t.Fatal(\"bad\") }\n}\n")

	// pkg/b: imports pkg/a
	writeFile(t, ws, "pkg/b/b.go", "package b\n\nimport \"example.com/demo/pkg/a\"\n\nfunc ValueB() int { return a.ValueA() + 1 }\n")
	writeFile(t, ws, "pkg/b/b_test.go", "package b\n\nimport \"testing\"\n\nfunc TestValueB(t *testing.T) {\n\tif ValueB() != 2 { t.Fatal(\"bad\") }\n}\n")

	// pkg/c: imports pkg/b (transitively depends on pkg/a)
	writeFile(t, ws, "pkg/c/c.go", "package c\n\nimport \"example.com/demo/pkg/b\"\n\nfunc ValueC() int { return b.ValueB() + 1 }\n")
	writeFile(t, ws, "pkg/c/c_test.go", "package c\n\nimport \"testing\"\n\nfunc TestValueC(t *testing.T) {\n\tif ValueC() != 3 { t.Fatal(\"bad\") }\n}\n")

	// pkg/isolated: completely independent package
	writeFile(t, ws, "pkg/isolated/iso.go", "package isolated\n\nfunc Iso() string { return \"ok\" }\n")
	writeFile(t, ws, "pkg/isolated/iso_test.go", "package isolated\n\nimport \"testing\"\n\nfunc TestIso(t *testing.T) {\n\tif Iso() != \"ok\" { t.Fatal(\"bad\") }\n}\n")

	return ws
}

func TestBuildGoDependencyGraphAndTransitiveImpact(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)

	g, err := Build(ws, "240-S", "")
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if g.Language != "go" || g.ShipmentID != "240-S" {
		t.Fatalf("unexpected graph metadata: lang=%q shipment=%q", g.Language, g.ShipmentID)
	}
	if len(g.Nodes) != 4 {
		t.Fatalf("expected 4 Go package nodes, got %d: %+v", len(g.Nodes), g.Nodes)
	}

	// Touching pkg/a/a.go should transitively impact pkg/a, pkg/b, and pkg/c, but NOT pkg/isolated
	sel := SelectImpacted(g, []string{"pkg/a/a.go"}, false, "")
	if sel.FullSuiteFallback {
		t.Fatalf("unexpected full_suite_fallback: %s", sel.FallbackReason)
	}
	expectedSelected := []string{"./pkg/a", "./pkg/b", "./pkg/c"}
	if !slices.Equal(sel.SelectedTests, expectedSelected) {
		t.Fatalf("expected SelectedTests=%v, got %v", expectedSelected, sel.SelectedTests)
	}
	expectedSkipped := []string{"./pkg/isolated"}
	if !slices.Equal(sel.SkippedTests, expectedSkipped) {
		t.Fatalf("expected SkippedTests=%v, got %v", expectedSkipped, sel.SkippedTests)
	}
	if !strings.Contains(sel.Command, "go test ./pkg/a ./pkg/b ./pkg/c") {
		t.Fatalf("unexpected selective command: %q", sel.Command)
	}

	// Touching pkg/c/c.go should ONLY impact pkg/c (skipping pkg/a, pkg/b, pkg/isolated — 75% reduction!)
	selC := SelectImpacted(g, []string{"pkg/c/c.go"}, false, "")
	if !slices.Equal(selC.SelectedTests, []string{"./pkg/c"}) {
		t.Fatalf("expected only [./pkg/c] selected when touching leaf dependent pkg/c, got %v", selC.SelectedTests)
	}
	if len(selC.SkippedTests) != 3 || selC.ReductionRatio < 0.74 {
		t.Fatalf("expected 3 skipped tests and ~0.75 reduction ratio, got skipped=%v ratio=%v", selC.SkippedTests, selC.ReductionRatio)
	}

	// Touching only docs/README.md should result in NoTestsImpacted=true and Command=""
	selDocs := SelectImpacted(g, []string{"docs/README.md"}, false, "")
	if !selDocs.NoTestsImpacted || selDocs.Command != "" || len(selDocs.SelectedTests) != 0 {
		t.Fatalf("expected NoTestsImpacted=true for docs-only change, got %+v", selDocs)
	}
}

func TestShipmentGraphPersistenceAndCumulativeTouches(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)

	// Task 1 in shipment 240-S modifies pkg/c/c.go
	res1, err := RunSelective(ws, "240-S", "", []string{"pkg/c/c.go"}, true, "")
	if err != nil {
		t.Fatalf("RunSelective task 1 failed: %v", err)
	}
	if !res1.Passed || !res1.Executed {
		t.Fatalf("expected task 1 selective run to pass, got %+v", res1)
	}
	if !slices.Equal(res1.Selection.SelectedTests, []string{"./pkg/c"}) {
		t.Fatalf("expected task 1 to run only ./pkg/c, got %v", res1.Selection.SelectedTests)
	}

	// Task 2 in shipment 240-S adds a brand-new package pkg/newfeature with its own test
	writeFile(t, ws, "pkg/newfeature/nf.go", "package newfeature\n\nfunc Feature() bool { return true }\n")
	writeFile(t, ws, "pkg/newfeature/nf_test.go", "package newfeature\n\nimport \"testing\"\n\nfunc TestFeature(t *testing.T) {\n\tif !Feature() { t.Fatal(\"fail\") }\n}\n")

	res2, err := RunSelective(ws, "240-S", "", []string{"pkg/newfeature/nf.go", "pkg/newfeature/nf_test.go"}, true, "")
	if err != nil {
		t.Fatalf("RunSelective task 2 failed: %v", err)
	}
	if !res2.Passed {
		t.Fatalf("expected task 2 selective run to pass: stderr=%s", res2.Stderr)
	}
	// Cumulative shipment regression should include ./pkg/c AND ./pkg/newfeature, while still skipping ./pkg/a, ./pkg/b, ./pkg/isolated
	expectedCumulative := []string{"./pkg/c", "./pkg/newfeature"}
	if !slices.Equal(res2.Selection.SelectedTests, expectedCumulative) {
		t.Fatalf("expected cumulative shipment tests %v, got %v", expectedCumulative, res2.Selection.SelectedTests)
	}

	// Verify persisted graph file exists at .gsd/test-graphs/240-S.json and has 2 execution log entries
	loaded, err := Load(ws, "240-S")
	if err != nil {
		t.Fatalf("Load persisted shipment graph failed: %v", err)
	}
	if len(loaded.ExecutionLog) != 2 {
		t.Fatalf("expected 2 execution log records in persisted shipment graph, got %d", len(loaded.ExecutionLog))
	}
}

func TestGlobalConfigChangeTriggersFullSuiteFallback(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	g, err := Build(ws, "240-S", "")
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	sel := SelectImpacted(g, []string{"go.mod"}, false, "")
	if !sel.FullSuiteFallback || sel.FallbackReason == "" {
		t.Fatalf("expected FullSuiteFallback when go.mod changes, got %+v", sel)
	}
	if len(sel.SelectedTests) != 4 {
		t.Fatalf("expected all 4 test packages selected on fallback, got %v", sel.SelectedTests)
	}
}

func TestPythonAndTypeScriptDependencyGraphSelection(t *testing.T) {
	// 1. Python workspace fixture
	pyWs := t.TempDir()
	writeFile(t, pyWs, "pyproject.toml", "[project]\nname = \"pydemo\"\n")
	writeFile(t, pyWs, "app/core.py", "def add(x, y):\n    return x + y\n")
	writeFile(t, pyWs, "app/service.py", "from app.core import add\n\ndef compute(x):\n    return add(x, 10)\n")
	writeFile(t, pyWs, "app/unrelated.py", "def noop():\n    return True\n")
	writeFile(t, pyWs, "tests/test_service.py", "from app.service import compute\n\ndef test_compute():\n    assert compute(5) == 15\n")
	writeFile(t, pyWs, "tests/test_unrelated.py", "from app.unrelated import noop\n\ndef test_noop():\n    assert noop()\n")

	pyGraph, err := Build(pyWs, "py-S", "")
	if err != nil {
		t.Fatalf("Python Build failed: %v", err)
	}
	if pyGraph.Language != "python" {
		t.Fatalf("expected language=python, got %q", pyGraph.Language)
	}
	pySel := SelectImpacted(pyGraph, []string{"app/core.py"}, false, "")
	if !slices.Equal(pySel.SelectedTests, []string{"tests/test_service.py"}) {
		t.Fatalf("expected Python transitive impact to select [tests/test_service.py], got %v", pySel.SelectedTests)
	}
	if !slices.Equal(pySel.SkippedTests, []string{"tests/test_unrelated.py"}) {
		t.Fatalf("expected [tests/test_unrelated.py] skipped, got %v", pySel.SkippedTests)
	}

	// 2. TypeScript workspace fixture
	tsWs := t.TempDir()
	writeFile(t, tsWs, "package.json", `{"name": "tsdemo"}`)
	writeFile(t, tsWs, "src/math.ts", "export const double = (n: number) => n * 2;\n")
	writeFile(t, tsWs, "src/calc.ts", "import { double } from './math';\nexport const quad = (n: number) => double(double(n));\n")
	writeFile(t, tsWs, "src/other.ts", "export const hello = () => 'hi';\n")
	writeFile(t, tsWs, "src/calc.test.ts", "import { quad } from './calc';\n")
	writeFile(t, tsWs, "src/other.test.ts", "import { hello } from './other';\n")

	tsGraph, err := Build(tsWs, "ts-S", "")
	if err != nil {
		t.Fatalf("TypeScript Build failed: %v", err)
	}
	if tsGraph.Language != "typescript" {
		t.Fatalf("expected language=typescript, got %q", tsGraph.Language)
	}
	tsSel := SelectImpacted(tsGraph, []string{"src/math.ts"}, false, "")
	if !slices.Equal(tsSel.SelectedTests, []string{"src/calc.test.ts"}) {
		t.Fatalf("expected TS transitive impact to select [src/calc.test.ts], got %v", tsSel.SelectedTests)
	}
	if !slices.Equal(tsSel.SkippedTests, []string{"src/other.test.ts"}) {
		t.Fatalf("expected [src/other.test.ts] skipped, got %v", tsSel.SkippedTests)
	}
}

func TestDogfoodGSDWorkspaceSelectiveGraph(t *testing.T) {
	repoRoot := version.Home()
	g, err := Build(repoRoot, "dogfood-S", "")
	if err != nil {
		t.Fatalf("Build on GSD repo failed: %v", err)
	}
	if len(g.Nodes) < 23 {
		t.Fatalf("expected >= 23 Go package nodes in GSD repo, got %d", len(g.Nodes))
	}

	// Touching internal/detectors/art/art01.go should impact ONLY ./cmd/gsd, ./internal/cli, and ./internal/detectors/art
	sel := SelectImpacted(g, []string{"internal/detectors/art/art01.go"}, false, "")
	expected := []string{"./cmd/gsd", "./internal/cli", "./internal/detectors/art"}
	if !slices.Equal(sel.SelectedTests, expected) {
		t.Fatalf("expected touching internal/detectors/art/art01.go to select %v, got %v", expected, sel.SelectedTests)
	}
	if sel.ReductionRatio < 0.80 {
		t.Fatalf("expected >80%% test target reduction for leaf package change, got %.2f", sel.ReductionRatio)
	}
}

const (
	referencesBoundaryMarker = "231.005-T:TestReferencesModuleBoundaryExcludesUninitializedAndInitializedSubmoduleRecipes"
	nestedModuleMarker       = "231.005-T:TestBuildGoGraphSkipsNestedGoModSubdirectories"
)

func assertDistinctModuleMarkers(t *testing.T) {
	t.Helper()
	if referencesBoundaryMarker == nestedModuleMarker {
		t.Fatal("RED roster markers must be distinct")
	}
}

func TestReferencesModuleBoundaryExcludesUninitializedAndInitializedSubmoduleRecipes(t *testing.T) {
	assertDistinctModuleMarkers(t)
	const marker = referencesBoundaryMarker
	root := version.Home()
	mod, err := os.ReadFile(filepath.Join(root, "references", "go.mod"))
	if err != nil {
		t.Fatalf("read references module boundary: %v", err)
	}
	if string(mod) != "module github.com/softwaresalt/GSD/references\n\ngo 1.24.0\n" {
		t.Fatalf("unexpected references module: %q", mod)
	}
	list := exec.Command("go", "list", "./...")
	list.Dir = root
	list.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	out, err := list.CombinedOutput()
	if err != nil {
		t.Fatalf("go list root: %v\n%s", err, out)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if pkg == "github.com/softwaresalt/GSD/references" || strings.HasPrefix(pkg, "github.com/softwaresalt/GSD/references/") {
			t.Errorf("root go list includes references package %q", pkg)
		}
	}

	for _, initialized := range []bool{false, true} {
		t.Run(map[bool]string{false: "uninitialized", true: "initialized"}[initialized], func(t *testing.T) {
			ws := setupGoWorkspaceFixture(t)
			writeFile(t, ws, "references/go.mod", "module example.com/demo/references\n\ngo 1.24.0\n")
			if !shouldExcludeNestedModuleDir(ws, filepath.Join(ws, "references")) {
				t.Errorf("%s: nested references module must be excluded", marker)
			}
			if initialized {
				writeFile(t, ws, "references/awesome-copilot/cookbook/copilot-sdk/go/recipe/main.go", "package main\nimport _ \"github.com/github/copilot-sdk/go\"\nfunc main() {}\n")
			}
			cmd := exec.Command("go", "build", "./...")
			cmd.Dir = ws
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("go build fixture: %v\n%s", err, out)
			}
			g, err := Build(ws, "231-S", "")
			if err != nil {
				t.Fatalf("Build fixture: %v", err)
			}
			for id := range g.Nodes {
				if id == "./references" || strings.HasPrefix(id, "./references/") {
					t.Errorf("%s: graph contains references node %q", marker, id)
				}
			}
			for file := range g.FileHashes {
				if strings.HasPrefix(file, "references/") {
					t.Errorf("%s: graph hashes references file %q", marker, file)
				}
			}
		})
	}
}

func TestNestedReferencesDirectoriesRemainInGraphs(t *testing.T) {
	tests := []struct {
		name, marker, source, sourceText, test, testText, selected string
	}{
		{"go", "go.mod", "src/references/ref.go", "package references\n", "src/references/ref_test.go", "package references\n", "./src/references"},
		{"python", "pyproject.toml", "src/references/ref.py", "value = 1\n", "src/references/test_ref.py", "from references.ref import value\n", "src/references/test_ref.py"},
		{"typescript", "package.json", "src/references/ref.ts", "export const value = 1;\n", "src/references/ref.test.ts", "import { value } from './ref';\n", "src/references/ref.test.ts"},
		{"rust", "Cargo.toml", "src/references/ref.rs", "#[test]\nfn test_ref() {}\n", "src/references/ref.rs", "#[test]\nfn test_ref() {}\n", "src/references/ref.rs"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			writeFile(t, ws, tc.marker, "module example.com/demo\n")
			writeFile(t, ws, tc.source, tc.sourceText)
			writeFile(t, ws, tc.test, tc.testText)
			writeFile(t, ws, "references/excluded"+filepath.Ext(tc.source), tc.sourceText)
			if tc.name == "go" {
				writeFile(t, ws, "src/references/external/go.mod", "module example.com/external\n")
				writeFile(t, ws, "src/references/external/external.go", "package external\n")
			}
			g, err := Build(ws, "231-S", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := g.FileHashes[tc.source]; !ok {
				t.Errorf("nested source %s not hashed", tc.source)
			}
			for file := range g.FileHashes {
				if strings.HasPrefix(file, "references/") {
					t.Errorf("root references file %s was included", file)
				}
				if tc.name == "go" && strings.HasPrefix(file, "src/references/external/") {
					t.Errorf("nested Go module file %s was included", file)
				}
			}
			sel := SelectImpacted(g, []string{tc.source}, false, "")
			if sel.FullSuiteFallback || !slices.Contains(sel.SelectedTests, tc.selected) {
				t.Errorf("nested source must select %s without fallback: %+v", tc.selected, sel)
			}
		})
	}
}

func TestNestedReferencesContributeToLanguageDetection(t *testing.T) {
	ws := t.TempDir()
	writeFile(t, ws, "src/references/app.py", "value = 1\n")
	writeFile(t, ws, "references/excluded.go", "package excluded\n")
	if got := detectWorkspaceLanguage(ws); got != "python" {
		t.Errorf("language = %q, want python", got)
	}
}

func TestBuildGoGraphSkipsNestedGoModSubdirectories(t *testing.T) {
	assertDistinctModuleMarkers(t)
	const marker = nestedModuleMarker
	ws := setupGoWorkspaceFixture(t)
	writeFile(t, ws, "nested/go.mod", "module example.com/nested\n\ngo 1.24.0\n")
	writeFile(t, ws, "nested/pkg/nested.go", "package nested\n")
	writeFile(t, ws, "references/fixture.go", "package fixture\n")
	if !shouldExcludeNestedModuleDir(ws, filepath.Join(ws, "nested")) {
		t.Errorf("%s: nested module must be excluded", marker)
	}
	g, err := Build(ws, "231-S", "")
	if err != nil {
		t.Fatalf("Build fixture: %v", err)
	}
	for id := range g.Nodes {
		if id == "./nested" || strings.HasPrefix(id, "./nested/") || id == "./references" || strings.HasPrefix(id, "./references/") {
			t.Errorf("%s: graph contains excluded node %q", marker, id)
		}
	}
	for file := range g.FileHashes {
		if strings.HasPrefix(file, "nested/") || strings.HasPrefix(file, "references/") {
			t.Errorf("%s: graph hashes excluded file %q", marker, file)
		}
	}
	if _, ok := g.Nodes["./pkg/a"]; !ok {
		t.Error("root module package ./pkg/a missing from graph")
	}
	for _, file := range []string{"go.mod", "nested/go.mod", "references/go.mod"} {
		if sel := SelectImpacted(g, []string{file}, false, ""); !sel.FullSuiteFallback {
			t.Errorf("changing %s must trigger full suite fallback: %+v", file, sel)
		}
	}

	languageWS := t.TempDir()
	writeFile(t, languageWS, "app.py", "print('root')\n")
	writeFile(t, languageWS, "nested/go.mod", "module example.com/nested\n\ngo 1.24.0\n")
	writeFile(t, languageWS, "nested/a.go", "package nested\n")
	writeFile(t, languageWS, "nested/b.go", "package nested\n")
	if got := detectWorkspaceLanguage(languageWS); got != "python" {
		t.Errorf("%s: nested module changed workspace language: got %q, want python", marker, got)
	}
}

func runGitForTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return string(out)
}

func TestRunSelectiveAndSelectFailClosedOnInvalidBaseRefAndUseStrictDiscovery(t *testing.T) {
	const marker = "238.001-T:TestRunSelectiveAndSelectFailClosedOnInvalidBaseRefAndUseStrictDiscovery"

	// 1. Non-Git workspace with empty explicitFiles must fail closed.
	nonGitWS := setupGoWorkspaceFixture(t)
	if _, err := RunSelective(nonGitWS, "238-S", "HEAD", nil, false, ""); err == nil {
		t.Fatalf("%s: expected RunSelective on non-git workspace to fail closed", marker)
	}

	// 2. Git workspace with invalid baseRefs must fail closed.
	ws := setupGoWorkspaceFixture(t)
	runGitForTest(t, ws, "init", "-b", "main")
	runGitForTest(t, ws, "config", "user.email", "test@example.com")
	runGitForTest(t, ws, "config", "user.name", "Test User")
	runGitForTest(t, ws, "add", ".")
	runGitForTest(t, ws, "commit", "-m", "initial")

	for _, badRef := range []string{"--bad-flag", "HEAD:pkg/c/c.go", "bad ref", "HEAD\n--flag", "nonexistent-ref-xyz"} {
		if _, err := RunSelective(ws, "238-S", badRef, nil, false, ""); err == nil {
			t.Fatalf("%s: expected RunSelective to fail closed for invalid baseRef %q", marker, badRef)
		}
	}

	// 3. NUL-delimited discovery with spaces and non-ASCII filename, plus sanitized Git env preserving GIT_CEILING_DIRECTORIES.
	writeFile(t, ws, "pkg/c/café notes.go", "package c\n\nfunc Cafe() int { return 42 }\n")
	writeFile(t, ws, "pkg/c/env_check_test.go", `package c

import (
	"os"
	"testing"
)

func TestChildGitEnvSanitizedAndCeilingPreserved(t *testing.T) {
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		if v := os.Getenv(k); v != "" {
			t.Fatalf("expected %s to be scrubbed, got %q", k, v)
		}
	}
	if got := os.Getenv("GIT_CEILING_DIRECTORIES"); got != "/tmp/ceiling-test" {
		t.Fatalf("expected GIT_CEILING_DIRECTORIES=/tmp/ceiling-test, got %q", got)
	}
}
`)
	t.Setenv("GIT_DIR", "/tmp/poisoned-git-dir")
	t.Setenv("GIT_WORK_TREE", "/tmp/poisoned-work-tree")
	t.Setenv("GIT_INDEX_FILE", "/tmp/poisoned-index")
	t.Setenv("GIT_CEILING_DIRECTORIES", "/tmp/ceiling-test")

	res, err := RunSelective(ws, "238-S", "", nil, false, "")
	if err != nil {
		t.Fatalf("%s: RunSelective failed: %v", marker, err)
	}
	if !res.Executed || !res.Passed {
		t.Fatalf("%s: expected selective run to pass, got executed=%v passed=%v exit=%d stdout=%s stderr=%s", marker, res.Executed, res.Passed, res.ExitCode, res.Stdout, res.Stderr)
	}
	if !slices.Contains(res.Selection.TouchedFiles, "pkg/c/café notes.go") {
		t.Fatalf("%s: expected TouchedFiles to preserve non-ASCII space path, got %v", marker, res.Selection.TouchedFiles)
	}
	if !slices.Equal(res.Selection.SelectedTests, []string{"./pkg/c"}) {
		t.Fatalf("%s: expected [./pkg/c], got %v", marker, res.Selection.SelectedTests)
	}
}

func TestArtifactEdgesAndDAGInnerLoop(t *testing.T) {
	// 1. Live GSD repository: template, .github, schema, and .gsd/config.yaml edits select contract packages without full-suite fallback.
	repoRoot := version.Home()
	g, err := Build(repoRoot, "wave1-artifact-edges", "")
	if err != nil {
		t.Fatalf("Build on GSD repo failed: %v", err)
	}

	selTmpl := SelectImpacted(g, []string{"templates/skills/gsd-interview-me/SKILL.md.tmpl"}, false, "")
	if selTmpl.FullSuiteFallback || selTmpl.NoTestsImpacted {
		t.Fatalf("expected selective contract tests for template edit, got fallback=%v noTests=%v (%s)", selTmpl.FullSuiteFallback, selTmpl.NoTestsImpacted, selTmpl.FallbackReason)
	}
	for _, want := range []string{"./internal/checkpoint", "./internal/frontmatter", "./internal/verifyworkspace"} {
		if !slices.Contains(selTmpl.SelectedTests, want) {
			t.Fatalf("expected %s in template contract tests, got %v", want, selTmpl.SelectedTests)
		}
	}

	selSchema := SelectImpacted(g, []string{"schemas/harness-config.schema.json"}, false, "")
	if selSchema.FullSuiteFallback || selSchema.NoTestsImpacted {
		t.Fatalf("expected selective contract tests for schema edit, got %+v", selSchema)
	}
	for _, want := range []string{"./internal/cli", "./internal/jsonschema", "./internal/schemacontracts", "./internal/verifyworkspace"} {
		if !slices.Contains(selSchema.SelectedTests, want) {
			t.Fatalf("expected %s in schema contract packages, got %v", want, selSchema.SelectedTests)
		}
	}

	selCfg := SelectImpacted(g, []string{".gsd/config.yaml"}, false, "")
	if selCfg.FullSuiteFallback {
		t.Fatalf(".gsd/config.yaml must select targeted config/routing/verifyworkspace tests instead of full_suite_fallback: %+v", selCfg)
	}
	for _, want := range []string{"./internal/gates", "./internal/modelrouting", "./internal/schemacontracts", "./internal/verifyworkspace"} {
		if !slices.Contains(selCfg.SelectedTests, want) {
			t.Fatalf("expected %s in config contract packages, got %v", want, selCfg.SelectedTests)
		}
	}

	// Consumer workspace without GSD internal packages falls back to full suite when .gsd/config.yaml changes.
	consumerWS := setupGoWorkspaceFixture(t)
	consumerG, err := Build(consumerWS, "consumer-cfg", "")
	if err != nil {
		t.Fatalf("Build consumer workspace failed: %v", err)
	}
	if selConsumerCfg := SelectImpacted(consumerG, []string{".gsd/config.yaml"}, false, ""); !selConsumerCfg.FullSuiteFallback {
		t.Fatalf("expected consumer workspace .gsd/config.yaml change to fall back to full suite, got %+v", selConsumerCfg)
	}

	// Invalid configured target in .gsd/config.yaml (with schema_version 1.5.0) fails closed at Build time with target-specific error.
	badWS := setupGoWorkspaceFixture(t)
	writeFile(t, badWS, ".gsd/config.yaml", "schema_version: \"1.5.0\"\ntest_graph:\n  artifact_edges:\n    - glob: \"migrations/**\"\n      targets: [\"./pkg/does-not-exist\"]\n")
	if _, err := Build(badWS, "bad-edges", ""); err == nil || !strings.Contains(err.Error(), "./pkg/does-not-exist") || !strings.Contains(err.Error(), "unknown target node") {
		t.Fatalf("expected Build to fail closed naming unknown target ./pkg/does-not-exist, got %v", err)
	}

	// Pre-1.5.0 config carrying test_graph block fails closed at version check.
	pre15WS := setupGoWorkspaceFixture(t)
	writeFile(t, pre15WS, ".gsd/config.yaml", "schema_version: \"1.4.0\"\ntest_graph:\n  artifact_edges:\n    - glob: \"migrations/**\"\n      targets: [\"./pkg/b\"]\n")
	if _, err := Build(pre15WS, "pre15-edges", ""); err == nil || !strings.Contains(err.Error(), "requires schema_version \"1.5.0\"") {
		t.Fatalf("expected pre-1.5.0 test_graph config to fail closed at version check, got %v", err)
	}

	// Configured --runner (e.g. "npm test", "go test ./... -count=1", or Rust "cargo test --workspace")
	// strips "./..." anywhere in argv for selective Go runs, preserves full-suite commands on fallback,
	// and avoids passing .rs file paths as Cargo test-name filters.
	if got := normalizeBaseRunner("typescript", "npm test"); got != "npm test --" {
		t.Fatalf("expected typescript 'npm test' runner to normalize to 'npm test --', got %q", got)
	}
	if got := normalizeBaseRunner("go", "go test ./... -count=1"); got != "go test -count=1" {
		t.Fatalf("expected trailing-flags Go runner to strip ./..., got %q", got)
	}
	selGoFlags := SelectImpacted(consumerG, []string{"pkg/b/b.go"}, false, "go test ./... -count=1")
	if selGoFlags.Command != "go test -count=1 ./pkg/b ./pkg/c" {
		t.Fatalf("expected selective Go command with trailing flags 'go test -count=1 ./pkg/b ./pkg/c', got %q", selGoFlags.Command)
	}
	if fbGoFlags := SelectImpacted(consumerG, []string{"go.mod"}, false, "go test ./... -count=1"); fbGoFlags.Command != "go test ./... -count=1" {
		t.Fatalf("expected fallback Go command to preserve 'go test ./... -count=1', got %q", fbGoFlags.Command)
	}
	if fb := SelectImpacted(consumerG, []string{"go.mod"}, false, "npm test"); fb.Command != "npm test" {
		t.Fatalf("expected explicit --runner 'npm test' to be preserved on FullSuiteFallback, got %q", fb.Command)
	}

	rustWS := t.TempDir()
	writeFile(t, rustWS, "Cargo.toml", "[package]\nname = \"demo\"\nversion = \"0.1.0\"\n")
	writeFile(t, rustWS, "src/lib.rs", "#[test]\nfn works() {}\n")
	rustG, rErr := Build(rustWS, "rust-sel", "")
	if rErr != nil {
		t.Fatalf("Build rust workspace failed: %v", rErr)
	}
	selRust := SelectImpacted(rustG, []string{"src/lib.rs"}, false, "cargo test --workspace")
	if selRust.Command != "cargo test --workspace" {
		t.Fatalf("expected impacted Rust command to run configured Cargo command without .rs filter, got %q", selRust.Command)
	}
	selRustDocs := SelectImpacted(rustG, []string{"README.md"}, false, "cargo test --workspace")
	if !selRustDocs.NoTestsImpacted || selRustDocs.Command != "" {
		t.Fatalf("expected non-code Rust edit to skip Cargo execution, got %+v", selRustDocs)
	}

	// Recursive ** glob segment matching across 0, 1, and multiple directory levels.
	if !matchArtifactGlob("**/*.tmpl", "root.tmpl") || !matchArtifactGlob("**/*.tmpl", "a/b/c.tmpl") || !matchArtifactGlob("templates/*/**", "templates/skills/x/SKILL.md.tmpl") {
		t.Fatal("expected segment-aware ** glob matching across 0, 1, and multiple levels")
	}

	// 2. Custom test_graph.artifact_edges in .gsd/config.yaml (direct vs transitive).
	ws := setupGoWorkspaceFixture(t)
	writeFile(t, ws, ".gsd/config.yaml", `schema_version: "1.5.0"
test_graph:
  artifact_edges:
    - glob: "migrations/**"
      targets: ["./pkg/b"]
    - glob: "contracts/*.yaml"
      targets: ["./pkg/a"]
      transitive: true
`)
	customG, err := Build(ws, "custom-edges", "")
	if err != nil {
		t.Fatalf("Build custom workspace failed: %v", err)
	}

	selMig := SelectImpacted(customG, []string{"migrations/001_init.sql"}, false, "")
	if selMig.FullSuiteFallback || !slices.Equal(selMig.SelectedTests, []string{"./pkg/b"}) {
		t.Fatalf("expected direct artifact edge [./pkg/b], got %+v", selMig)
	}

	selContract := SelectImpacted(customG, []string{"contracts/api.yaml"}, false, "")
	if selContract.FullSuiteFallback || !slices.Equal(selContract.SelectedTests, []string{"./pkg/a", "./pkg/b", "./pkg/c"}) {
		t.Fatalf("expected transitive artifact edge [./pkg/a ./pkg/b ./pkg/c] skipping ./pkg/isolated, got %+v", selContract)
	}
}
