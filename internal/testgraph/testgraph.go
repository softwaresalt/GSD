// Package testgraph implements shipment-scoped dependency graph construction,
// transitive reverse-dependency impact analysis, and selective test execution.
package testgraph

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"gopkg.in/yaml.v3"
)

// SchemaVersion is the schema version for persisted shipment test dependency graphs.
const SchemaVersion = "1.0.0"

// Node represents a code module/package/file node in the dependency graph.
type Node struct {
	ID         string   `json:"id"`
	Language   string   `json:"language"`
	ImportPath string   `json:"import_path,omitempty"`
	Dir        string   `json:"dir"`
	Files      []string `json:"files"`
	TestFiles  []string `json:"test_files"`
	HasTests   bool     `json:"has_tests"`
	DependsOn  []string `json:"depends_on"`
	DependedBy []string `json:"depended_by"`
}

// RunRecord records a selective test execution event on a shipment graph.
type RunRecord struct {
	Timestamp          string             `json:"timestamp"`
	TouchedFiles       []string           `json:"touched_files"`
	SelectedTests      []string           `json:"selected_tests"`
	Command            string             `json:"command"`
	Passed             bool               `json:"passed"`
	ExitCode           int                `json:"exit_code"`
	DurationMs         float64            `json:"duration_ms"`
	Completed          bool               `json:"completed,omitempty"`
	TimedOut           bool               `json:"timed_out,omitempty"`
	PackageDurationsMs map[string]float64 `json:"package_durations_ms,omitempty"`
	TimeoutDecision    *TimeoutDecision   `json:"timeout_decision,omitempty"`
}

// ArtifactEdge maps non-code artifact globs (templates, schemas, configs, SQL migrations)
// to contract or integration test node IDs in the workspace dependency graph.
type ArtifactEdge struct {
	Glob       string   `json:"glob" yaml:"glob"`
	Targets    []string `json:"targets" yaml:"targets"`
	Transitive bool     `json:"transitive,omitempty" yaml:"transitive,omitempty"`
}

// Graph is the persisted dependency graph and cumulative touch state for a shipment.
type Graph struct {
	SchemaVersion string            `json:"schema_version"`
	ShipmentID    string            `json:"shipment_id"`
	Workspace     string            `json:"workspace"`
	Language      string            `json:"language"`
	ModulePath    string            `json:"module_path,omitempty"`
	BaseRef       string            `json:"base_ref,omitempty"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
	Nodes         map[string]*Node  `json:"nodes"`
	ArtifactEdges []ArtifactEdge    `json:"artifact_edges,omitempty"`
	FileHashes    map[string]string `json:"file_hashes"`
	TouchedFiles  []string          `json:"touched_files"`
	ImpactedNodes []string          `json:"impacted_nodes"`
	SelectedTests []string          `json:"selected_tests"`
	ExecutionLog  []RunRecord       `json:"execution_log,omitempty"`
}

// SelectionResult is the result of resolving impacted tests for a set of touched files.
type SelectionResult struct {
	SchemaVersion             string   `json:"schema_version"`
	ShipmentID                string   `json:"shipment_id"`
	Language                  string   `json:"language"`
	TouchedFiles              []string `json:"touched_files"`
	ImpactedNodes             []string `json:"impacted_nodes"`
	ImpactedDirs              []string `json:"impacted_dirs,omitempty"`
	SelectedTests             []string `json:"selected_tests"`
	SkippedTests              []string `json:"skipped_tests"`
	TotalTestTargets          int      `json:"total_test_targets"`
	ReductionRatio            float64  `json:"reduction_ratio"`
	FullSuiteFallback         bool     `json:"full_suite_fallback"`
	FallbackReason            string   `json:"fallback_reason,omitempty"`
	NoTestsImpacted           bool     `json:"no_tests_impacted"`
	Command                   string   `json:"command"`
	EstimatedDurationSumP90Ms float64  `json:"estimated_duration_sum_p90_ms,omitempty"`
}

// RunResult is the result of executing the selected tests.
type RunResult struct {
	Selection       SelectionResult  `json:"selection"`
	Executed        bool             `json:"executed"`
	Passed          bool             `json:"passed"`
	ExitCode        int              `json:"exit_code"`
	Stdout          string           `json:"stdout"`
	Stderr          string           `json:"stderr"`
	DurationMs      float64          `json:"duration_ms"`
	GraphPath       string           `json:"graph_path,omitempty"`
	TimeoutDecision *TimeoutDecision `json:"timeout_decision,omitempty"`
}

var (
	goModuleLineRe    = regexp.MustCompile(`(?m)^\s*module\s+(\S+)`)
	pyImportRe        = regexp.MustCompile(`(?m)^\s*(?:from\s+([A-Za-z0-9_.]+)\s+import|import\s+([A-Za-z0-9_.,\s]+))`)
	tsImportRe        = regexp.MustCompile(`(?m)(?:import\s+(?:[^'"]+from\s+)?|export\s+[^'"]+from\s+|require\s*\(\s*)['"]([^'"]+)['"]`)
	rustModUseRe      = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?(?:mod\s+([A-Za-z0-9_]+)\s*;|use\s+(?:crate|super)::([A-Za-z0-9_]+))`)
	safeIDRe          = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	goPackageTimingRe = regexp.MustCompile(`^(?:ok|FAIL)[ \t]+(\S+)[ \t]+([0-9]+(?:\.[0-9]+)?)s(?:[ \t]+.*)?$`)
)

var globalTriggerFiles = map[string]bool{
	"go.mod":            true,
	"go.sum":            true,
	"pyproject.toml":    true,
	"setup.py":          true,
	"setup.cfg":         true,
	"requirements.txt":  true,
	"package.json":      true,
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
	"tsconfig.json":     true,
	"Cargo.toml":        true,
	"Cargo.lock":        true,
	".gsd/gates.yaml":   true,
}

var defaultHarnessArtifactEdges = []ArtifactEdge{
	{
		Glob: "templates/**",
		Targets: []string{
			"./internal/bundle",
			"./internal/checkpoint",
			"./internal/detectors/par",
			"./internal/docsonlycheck",
			"./internal/eval",
			"./internal/frontmatter",
			"./internal/gates",
			"./internal/harnessread",
			"./internal/harnesssurfaces",
			"./internal/ops",
			"./internal/startupscript",
			"./internal/verifyworkspace",
		},
	},
	{
		Glob: ".github/**",
		Targets: []string{
			"./internal/bundle",
			"./internal/checkpoint",
			"./internal/detectors/par",
			"./internal/docsonlycheck",
			"./internal/eval",
			"./internal/frontmatter",
			"./internal/gates",
			"./internal/harnessread",
			"./internal/harnesssurfaces",
			"./internal/ops",
			"./internal/startupscript",
			"./internal/verifyworkspace",
		},
	},
	{Glob: "AGENTS.md", Targets: []string{"./internal/verifyworkspace"}},
	{Glob: ".gsd/harness-manifest.yaml", Targets: []string{"./internal/verifyworkspace"}},
	{Glob: ".gsd/workspace-profile.yaml", Targets: []string{"./internal/schemacontracts", "./internal/verifyworkspace"}, Transitive: true},
	{Glob: ".gsd/config.yaml", Targets: []string{"./internal/gates", "./internal/modelrouting", "./internal/schemacontracts", "./internal/verifyworkspace"}, Transitive: true},
	{Glob: "schemas/**", Targets: []string{"./internal/bundle", "./internal/checkpoint", "./internal/jsonschema", "./internal/schemacontracts", "./internal/verifyworkspace"}, Transitive: true},
}

func readContainedWorkspaceConfig(wsAbs string) ([]byte, bool, error) {
	gsdDir := filepath.Join(wsAbs, ".gsd")
	dirInfo, err := os.Lstat(gsdDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
		return nil, false, fmt.Errorf(".gsd directory is a symlink or non-directory")
	}
	cfgPath := filepath.Join(gsdDir, "config.yaml")
	info, err := os.Lstat(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf(".gsd/config.yaml is not a regular file")
	}
	realWS, err := filepath.EvalSymlinks(wsAbs)
	if err != nil {
		return nil, false, err
	}
	realCfg, err := filepath.EvalSymlinks(cfgPath)
	if err != nil {
		return nil, false, err
	}
	rel, err := filepath.Rel(realWS, realCfg)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, false, fmt.Errorf(".gsd/config.yaml escapes workspace root")
	}
	raw, err := os.ReadFile(realCfg)
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

func resolveArtifactEdges(wsAbs string, nodes map[string]*Node) ([]ArtifactEdge, error) {
	var configured []ArtifactEdge
	raw, found, err := readContainedWorkspaceConfig(wsAbs)
	if err != nil {
		return nil, fmt.Errorf("read .gsd/config.yaml for test_graph: %w", err)
	}
	if found {
		var rawRoot map[string]any
		if uErr := yaml.Unmarshal(raw, &rawRoot); uErr == nil {
			if _, hasTG := rawRoot["test_graph"]; hasTG {
				if sv, _ := rawRoot["schema_version"].(string); !schemacontracts.SupportsWorkflowRefactorSchemaVersion(sv) {
					return nil, fmt.Errorf("test_graph block in .gsd/config.yaml requires schema_version \"1.5.0\" or a later workflow-refactor schema (got %q)", strings.TrimSpace(sv))
				}
			}
		}
		var doc struct {
			TestGraph *struct {
				ArtifactEdges []ArtifactEdge `yaml:"artifact_edges"`
			} `yaml:"test_graph"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			if bytes.Contains(raw, []byte("test_graph:")) {
				return nil, fmt.Errorf("parse .gsd/config.yaml for test_graph: %w", err)
			}
			doc.TestGraph = nil
		}
		if doc.TestGraph != nil {
			for idx, edge := range doc.TestGraph.ArtifactEdges {
				rawTrim := strings.TrimSpace(edge.Glob)
				if strings.HasPrefix(rawTrim, "/") || strings.HasPrefix(rawTrim, `\`) || (len(rawTrim) >= 2 && rawTrim[1] == ':') {
					return nil, fmt.Errorf("test_graph.artifact_edges[%d] (%q): glob must be a workspace-relative path", idx, edge.Glob)
				}
				for _, rawSeg := range strings.Split(strings.ReplaceAll(rawTrim, `\`, "/"), "/") {
					if rawSeg == ".." {
						return nil, fmt.Errorf("test_graph.artifact_edges[%d] (%q): glob must not contain '..' traversal segments", idx, edge.Glob)
					}
				}
				glob := normalizeRelPath(edge.Glob)
				if glob == "" {
					return nil, fmt.Errorf("test_graph.artifact_edges[%d]: glob must not be empty", idx)
				}
				for _, seg := range strings.Split(glob, "/") {
					if seg == "**" {
						continue
					}
					if _, pErr := path.Match(seg, "probe"); pErr != nil {
						return nil, fmt.Errorf("test_graph.artifact_edges[%d] (%q): malformed glob pattern: %w", idx, glob, pErr)
					}
				}
				if len(edge.Targets) == 0 {
					return nil, fmt.Errorf("test_graph.artifact_edges[%d] (%q): targets must not be empty", idx, glob)
				}
				var validTargets []string
				for _, t := range edge.Targets {
					normT := strings.TrimSpace(t)
					if normT == "" {
						return nil, fmt.Errorf("test_graph.artifact_edges[%d] (%q): target must not be empty", idx, glob)
					}
					if _, ok := nodes[normT]; !ok {
						return nil, fmt.Errorf("test_graph.artifact_edges[%d] (%q): unknown target node %q", idx, glob, normT)
					}
					validTargets = append(validTargets, normT)
				}
				configured = append(configured, ArtifactEdge{
					Glob:       glob,
					Targets:    uniqueSorted(validTargets),
					Transitive: edge.Transitive,
				})
			}
		}
	}

	var resolved []ArtifactEdge
	resolved = append(resolved, configured...)
	for _, edge := range defaultHarnessArtifactEdges {
		var present []string
		for _, t := range edge.Targets {
			if _, ok := nodes[t]; ok {
				present = append(present, t)
			}
		}
		if len(present) > 0 {
			resolved = append(resolved, ArtifactEdge{
				Glob:       edge.Glob,
				Targets:    uniqueSorted(present),
				Transitive: edge.Transitive,
			})
		}
	}
	return resolved, nil
}

func matchGlobSegments(patSegs, pathSegs []string) bool {
	if len(patSegs) == 0 {
		return len(pathSegs) == 0
	}
	if patSegs[0] == "**" {
		if matchGlobSegments(patSegs[1:], pathSegs) {
			return true
		}
		if len(pathSegs) > 0 {
			return matchGlobSegments(patSegs, pathSegs[1:])
		}
		return false
	}
	if len(pathSegs) == 0 {
		return false
	}
	ok, err := path.Match(patSegs[0], pathSegs[0])
	if err != nil || !ok {
		return false
	}
	return matchGlobSegments(patSegs[1:], pathSegs[1:])
}

func matchArtifactGlob(pattern, relSlash string) bool {
	pat := normalizeRelPath(pattern)
	rel := normalizeRelPath(relSlash)
	if pat == "" || rel == "" {
		return false
	}
	return matchGlobSegments(strings.Split(pat, "/"), strings.Split(rel, "/"))
}

var ignoredWalkDirs = map[string]bool{
	".git":         true,
	".gsd":         true,
	".backlogit":   true,
	".backlog":     true,
	".engram":      true,
	".kbdb":        true,
	".graphtor":    true,
	".github":      true,
	"vendor":       true,
	"node_modules": true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	"templates":    true,
	"schemas":      true,
	"docs":         true,
	"references":   true,
}

// references is a workspace-root exclusion, not a reserved package name.
func ignoredWalkDir(wsAbs, dirPath string) bool {
	name := filepath.Base(dirPath)
	if name == "references" {
		return filepath.Clean(dirPath) == filepath.Join(filepath.Clean(wsAbs), name)
	}
	return ignoredWalkDirs[name]
}

func normalizeRelPath(p string) string {
	s := strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	s = strings.TrimPrefix(s, "./")
	return s
}

func sanitizeShipmentID(shipmentID string) string {
	s := strings.TrimSpace(shipmentID)
	if s == "" {
		return "workspace"
	}
	return safeIDRe.ReplaceAllString(s, "_")
}

// GraphFilePath returns the path to the persisted graph JSON file for shipmentID in workspace.
func GraphFilePath(workspace, shipmentID string) string {
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		wsAbs = workspace
	}
	return filepath.Join(wsAbs, ".gsd", "test-graphs", sanitizeShipmentID(shipmentID)+".json")
}

func sha256File(p string) string {
	raw, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func shouldExcludeNestedModuleDir(wsAbs, dirPath string) bool {
	if filepath.Clean(wsAbs) == filepath.Clean(dirPath) {
		return false
	}
	if filepath.Clean(dirPath) == filepath.Join(filepath.Clean(wsAbs), "references") {
		return true
	}
	info, err := os.Stat(filepath.Join(dirPath, "go.mod"))
	return err == nil && info.Mode().IsRegular()
}

func detectWorkspaceLanguage(wsAbs string) string {
	if _, err := os.Stat(filepath.Join(wsAbs, "go.mod")); err == nil {
		return "go"
	}
	if _, err := os.Stat(filepath.Join(wsAbs, "Cargo.toml")); err == nil {
		return "rust"
	}
	for _, pyMarker := range []string{"pyproject.toml", "setup.py", "requirements.txt"} {
		if _, err := os.Stat(filepath.Join(wsAbs, pyMarker)); err == nil {
			return "python"
		}
	}
	for _, tsMarker := range []string{"tsconfig.json", "package.json"} {
		if _, err := os.Stat(filepath.Join(wsAbs, tsMarker)); err == nil {
			return "typescript"
		}
	}
	counts := map[string]int{}
	_ = filepath.WalkDir(wsAbs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != wsAbs && (ignoredWalkDir(wsAbs, p) || shouldExcludeNestedModuleDir(wsAbs, p)) {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(d.Name())) {
		case ".go":
			counts["go"]++
		case ".py":
			counts["python"]++
		case ".ts", ".tsx", ".js", ".jsx":
			counts["typescript"]++
		case ".rs":
			counts["rust"]++
		}
		return nil
	})
	bestLang := "go"
	bestCount := 0
	for _, lang := range []string{"go", "python", "typescript", "rust"} {
		if counts[lang] > bestCount {
			bestCount = counts[lang]
			bestLang = lang
		}
	}
	return bestLang
}

func readGoModulePath(wsAbs string) string {
	raw, err := os.ReadFile(filepath.Join(wsAbs, "go.mod"))
	if err != nil {
		return ""
	}
	if m := goModuleLineRe.FindSubmatch(raw); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func uniqueSorted(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func goNodeIDForDir(relDir string) string {
	if relDir == "" || relDir == "." {
		return "."
	}
	return "./" + strings.TrimPrefix(strings.ReplaceAll(relDir, "\\", "/"), "./")
}

func buildGoGraph(wsAbs string, g *Graph) error {
	modPath := readGoModulePath(wsAbs)
	g.ModulePath = modPath

	type rawPkg struct {
		nodeID     string
		relDir     string
		importPath string
		files      []string
		testFiles  []string
		imports    map[string]bool
	}
	pkgsByDir := map[string]*rawPkg{}
	importPathToNodeID := map[string]string{}
	fset := token.NewFileSet()

	err := filepath.WalkDir(wsAbs, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		if d.IsDir() {
			if p != wsAbs && (ignoredWalkDir(wsAbs, p) || strings.HasPrefix(d.Name(), ".") || shouldExcludeNestedModuleDir(wsAbs, p)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(wsAbs, p)
		if err != nil {
			return nil
		}
		relSlash := normalizeRelPath(rel)
		g.FileHashes[relSlash] = sha256File(p)

		relDir := normalizeRelPath(filepath.Dir(rel))
		if relDir == "." {
			relDir = ""
		}
		nodeID := goNodeIDForDir(relDir)
		pkg, exists := pkgsByDir[relDir]
		if !exists {
			impPath := modPath
			if relDir != "" {
				if modPath != "" {
					impPath = modPath + "/" + relDir
				} else {
					impPath = relDir
				}
			}
			pkg = &rawPkg{
				nodeID:     nodeID,
				relDir:     relDir,
				importPath: impPath,
				imports:    map[string]bool{},
			}
			pkgsByDir[relDir] = pkg
			if impPath != "" {
				importPathToNodeID[impPath] = nodeID
			}
		}
		if strings.HasSuffix(d.Name(), "_test.go") {
			pkg.testFiles = append(pkg.testFiles, relSlash)
		} else {
			pkg.files = append(pkg.files, relSlash)
		}

		if astFile, pErr := parser.ParseFile(fset, p, nil, parser.ImportsOnly); pErr == nil {
			for _, imp := range astFile.Imports {
				if imp.Path != nil {
					unquoted, uErr := strconv.Unquote(imp.Path.Value)
					if uErr == nil {
						pkg.imports[unquoted] = true
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, pkg := range pkgsByDir {
		dirStr := pkg.relDir
		if dirStr == "" {
			dirStr = "."
		}
		g.Nodes[pkg.nodeID] = &Node{
			ID:         pkg.nodeID,
			Language:   "go",
			ImportPath: pkg.importPath,
			Dir:        dirStr,
			Files:      uniqueSorted(pkg.files),
			TestFiles:  uniqueSorted(pkg.testFiles),
			HasTests:   len(pkg.testFiles) > 0,
			DependsOn:  []string{},
			DependedBy: []string{},
		}
	}

	for _, pkg := range pkgsByDir {
		srcNode := g.Nodes[pkg.nodeID]
		for imp := range pkg.imports {
			if targetID, ok := importPathToNodeID[imp]; ok && targetID != pkg.nodeID {
				srcNode.DependsOn = append(srcNode.DependsOn, targetID)
				if dstNode, exists := g.Nodes[targetID]; exists {
					dstNode.DependedBy = append(dstNode.DependedBy, pkg.nodeID)
				}
			}
		}
	}

	for _, n := range g.Nodes {
		n.DependsOn = uniqueSorted(n.DependsOn)
		n.DependedBy = uniqueSorted(n.DependedBy)
	}
	return nil
}

func isPythonTestFile(relSlash string) bool {
	base := path.Base(relSlash)
	if base == "__init__.py" || base == "conftest.py" {
		return false
	}
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || strings.HasPrefix(relSlash, "tests/")
}

func buildPythonGraph(wsAbs string, g *Graph) error {
	modToNodeID := map[string]string{}
	fileImports := map[string][]string{}

	err := filepath.WalkDir(wsAbs, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		if d.IsDir() {
			if p != wsAbs && (ignoredWalkDir(wsAbs, p) || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".py") {
			return nil
		}
		rel, err := filepath.Rel(wsAbs, p)
		if err != nil {
			return nil
		}
		relSlash := normalizeRelPath(rel)
		g.FileHashes[relSlash] = sha256File(p)

		isTest := isPythonTestFile(relSlash)
		node := &Node{
			ID:         relSlash,
			Language:   "python",
			Dir:        normalizeRelPath(filepath.Dir(rel)),
			Files:      []string{},
			TestFiles:  []string{},
			HasTests:   isTest,
			DependsOn:  []string{},
			DependedBy: []string{},
		}
		if isTest {
			node.TestFiles = []string{relSlash}
		} else {
			node.Files = []string{relSlash}
		}
		g.Nodes[relSlash] = node

		noExt := strings.TrimSuffix(relSlash, ".py")
		dotted := strings.ReplaceAll(noExt, "/", ".")
		modToNodeID[dotted] = relSlash
		if strings.HasPrefix(dotted, "src.") {
			modToNodeID[strings.TrimPrefix(dotted, "src.")] = relSlash
		}
		if strings.HasSuffix(dotted, ".__init__") {
			pkgMod := strings.TrimSuffix(dotted, ".__init__")
			modToNodeID[pkgMod] = relSlash
		}

		if raw, rErr := os.ReadFile(p); rErr == nil {
			for _, m := range pyImportRe.FindAllStringSubmatch(string(raw), -1) {
				if m[1] != "" {
					fileImports[relSlash] = append(fileImports[relSlash], strings.TrimSpace(m[1]))
				}
				if m[2] != "" {
					for _, part := range strings.Split(m[2], ",") {
						tok := strings.Fields(strings.TrimSpace(part))
						if len(tok) > 0 {
							fileImports[relSlash] = append(fileImports[relSlash], tok[0])
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	for nodeID, imps := range fileImports {
		srcNode := g.Nodes[nodeID]
		for _, imp := range imps {
			cand := imp
			for cand != "" {
				if targetID, ok := modToNodeID[cand]; ok && targetID != nodeID {
					srcNode.DependsOn = append(srcNode.DependsOn, targetID)
					if dstNode, exists := g.Nodes[targetID]; exists {
						dstNode.DependedBy = append(dstNode.DependedBy, nodeID)
					}
					break
				}
				if idx := strings.LastIndex(cand, "."); idx > 0 {
					cand = cand[:idx]
				} else {
					break
				}
			}
		}
	}

	for _, n := range g.Nodes {
		n.DependsOn = uniqueSorted(n.DependsOn)
		n.DependedBy = uniqueSorted(n.DependedBy)
	}
	return nil
}

func isTSTestFile(relSlash string) bool {
	lower := strings.ToLower(relSlash)
	for _, suf := range []string{".test.ts", ".spec.ts", ".test.tsx", ".spec.tsx", ".test.js", ".spec.js", ".test.jsx", ".spec.jsx"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return strings.Contains(lower, "/__tests__/") || strings.HasPrefix(lower, "__tests__/")
}

func buildTSGraph(wsAbs string, g *Graph) error {
	fileImports := map[string][]string{}
	validExts := []string{".ts", ".tsx", ".js", ".jsx", ".mjs"}
	extSet := map[string]bool{".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true}

	err := filepath.WalkDir(wsAbs, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		if d.IsDir() {
			if p != wsAbs && (ignoredWalkDir(wsAbs, p) || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !extSet[ext] {
			return nil
		}
		rel, err := filepath.Rel(wsAbs, p)
		if err != nil {
			return nil
		}
		relSlash := normalizeRelPath(rel)
		g.FileHashes[relSlash] = sha256File(p)

		isTest := isTSTestFile(relSlash)
		node := &Node{
			ID:         relSlash,
			Language:   "typescript",
			Dir:        normalizeRelPath(filepath.Dir(rel)),
			Files:      []string{},
			TestFiles:  []string{},
			HasTests:   isTest,
			DependsOn:  []string{},
			DependedBy: []string{},
		}
		if isTest {
			node.TestFiles = []string{relSlash}
		} else {
			node.Files = []string{relSlash}
		}
		g.Nodes[relSlash] = node

		if raw, rErr := os.ReadFile(p); rErr == nil {
			for _, m := range tsImportRe.FindAllStringSubmatch(string(raw), -1) {
				if m[1] != "" {
					fileImports[relSlash] = append(fileImports[relSlash], m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	for nodeID, specs := range fileImports {
		srcNode := g.Nodes[nodeID]
		baseDir := path.Dir(nodeID)
		for _, spec := range specs {
			if !strings.HasPrefix(spec, ".") {
				continue
			}
			joined := normalizeRelPath(path.Clean(path.Join(baseDir, spec)))
			var candidates []string
			candidates = append(candidates, joined)
			for _, ext := range validExts {
				candidates = append(candidates, joined+ext, joined+"/index"+ext)
			}
			for _, cand := range candidates {
				if dstNode, exists := g.Nodes[cand]; exists && cand != nodeID {
					srcNode.DependsOn = append(srcNode.DependsOn, cand)
					dstNode.DependedBy = append(dstNode.DependedBy, nodeID)
					break
				}
			}
		}
	}

	for _, n := range g.Nodes {
		n.DependsOn = uniqueSorted(n.DependsOn)
		n.DependedBy = uniqueSorted(n.DependedBy)
	}
	return nil
}

func buildRustGraph(wsAbs string, g *Graph) error {
	modRefs := map[string][]string{}
	stemToNodeID := map[string]string{}

	err := filepath.WalkDir(wsAbs, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		if d.IsDir() {
			if p != wsAbs && (ignoredWalkDir(wsAbs, p) || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".rs") {
			return nil
		}
		rel, err := filepath.Rel(wsAbs, p)
		if err != nil {
			return nil
		}
		relSlash := normalizeRelPath(rel)
		g.FileHashes[relSlash] = sha256File(p)

		raw, _ := os.ReadFile(p)
		text := string(raw)
		hasTest := strings.Contains(text, "#[test]") || strings.Contains(text, "#[cfg(test)]") || strings.HasPrefix(relSlash, "tests/")

		node := &Node{
			ID:         relSlash,
			Language:   "rust",
			Dir:        normalizeRelPath(filepath.Dir(rel)),
			Files:      []string{relSlash},
			TestFiles:  []string{},
			HasTests:   hasTest,
			DependsOn:  []string{},
			DependedBy: []string{},
		}
		if hasTest {
			node.TestFiles = []string{relSlash}
		}
		g.Nodes[relSlash] = node

		stem := strings.TrimSuffix(path.Base(relSlash), ".rs")
		if stem != "lib" && stem != "main" && stem != "mod" {
			stemToNodeID[stem] = relSlash
		}
		for _, m := range rustModUseRe.FindAllStringSubmatch(text, -1) {
			if m[1] != "" {
				modRefs[relSlash] = append(modRefs[relSlash], m[1])
			}
			if m[2] != "" {
				modRefs[relSlash] = append(modRefs[relSlash], m[2])
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	for nodeID, refs := range modRefs {
		srcNode := g.Nodes[nodeID]
		for _, r := range refs {
			if targetID, ok := stemToNodeID[r]; ok && targetID != nodeID {
				srcNode.DependsOn = append(srcNode.DependsOn, targetID)
				if dstNode, exists := g.Nodes[targetID]; exists {
					dstNode.DependedBy = append(dstNode.DependedBy, nodeID)
				}
			}
		}
	}

	for _, n := range g.Nodes {
		n.DependsOn = uniqueSorted(n.DependsOn)
		n.DependedBy = uniqueSorted(n.DependedBy)
	}
	return nil
}

// Build constructs or updates a dependency Graph for workspace and optional shipmentID.
func Build(workspace, shipmentID, baseRef string) (*Graph, error) {
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(wsAbs)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("workspace directory not found: %s", wsAbs)
	}

	if shipmentID == "" {
		shipmentID = "workspace"
	}
	now := time.Now().UTC().Format(time.RFC3339)

	var prior *Graph
	if existing, lErr := Load(wsAbs, shipmentID); lErr == nil {
		prior = existing
	}

	lang := detectWorkspaceLanguage(wsAbs)
	g := &Graph{
		SchemaVersion: SchemaVersion,
		ShipmentID:    shipmentID,
		Workspace:     wsAbs,
		Language:      lang,
		BaseRef:       baseRef,
		CreatedAt:     now,
		UpdatedAt:     now,
		Nodes:         map[string]*Node{},
		FileHashes:    map[string]string{},
		TouchedFiles:  []string{},
		ImpactedNodes: []string{},
		SelectedTests: []string{},
	}
	if prior != nil {
		if prior.CreatedAt != "" {
			g.CreatedAt = prior.CreatedAt
		}
		if g.BaseRef == "" && prior.BaseRef != "" {
			g.BaseRef = prior.BaseRef
		}
		g.TouchedFiles = append(g.TouchedFiles, prior.TouchedFiles...)
		g.ExecutionLog = prior.ExecutionLog
	}

	switch lang {
	case "go":
		err = buildGoGraph(wsAbs, g)
	case "python":
		err = buildPythonGraph(wsAbs, g)
	case "typescript":
		err = buildTSGraph(wsAbs, g)
	case "rust":
		err = buildRustGraph(wsAbs, g)
	default:
		err = buildGoGraph(wsAbs, g)
	}
	if err != nil {
		return nil, err
	}
	edges, err := resolveArtifactEdges(wsAbs, g.Nodes)
	if err != nil {
		return nil, err
	}
	g.ArtifactEdges = edges

	// Detect hash-modified or newly added source/test files since prior snapshot
	if prior != nil && len(prior.FileHashes) > 0 {
		for fileRel, newHash := range g.FileHashes {
			if oldHash, existed := prior.FileHashes[fileRel]; !existed || oldHash != newHash {
				g.TouchedFiles = append(g.TouchedFiles, fileRel)
			}
		}
	}
	g.TouchedFiles = uniqueSorted(g.TouchedFiles)
	return g, nil
}

// Save writes the Graph to its canonical path under <workspace>/.gsd/test-graphs/.
func Save(g *Graph) (string, error) {
	if g == nil {
		return "", fmt.Errorf("cannot save nil Graph")
	}
	g.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	p := GraphFilePath(g.Workspace, g.ShipmentID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(p, append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// Load reads an existing shipment Graph from <workspace>/.gsd/test-graphs/<shipmentID>.json.
func Load(workspace, shipmentID string) (*Graph, error) {
	if shipmentID == "" {
		shipmentID = "workspace"
	}
	p := GraphFilePath(workspace, shipmentID)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var g Graph
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, err
	}
	if g.Nodes == nil {
		g.Nodes = map[string]*Node{}
	}
	if g.FileHashes == nil {
		g.FileHashes = map[string]string{}
	}
	return &g, nil
}

func defaultRunnerCommand(lang string) string {
	switch lang {
	case "go":
		return "go test"
	case "python":
		return "pytest"
	case "typescript":
		return "npx vitest run"
	case "rust":
		return "cargo test"
	default:
		return "go test"
	}
}

func quoteShellToken(tok string) string {
	if tok == "" {
		return `""`
	}
	if strings.ContainsAny(tok, " \t\"") {
		return `"` + strings.ReplaceAll(tok, `"`, `\"`) + `"`
	}
	return tok
}

func normalizeBaseRunner(lang, baseRunnerCmd string) string {
	trimmed := strings.TrimSpace(baseRunnerCmd)
	if trimmed == "" {
		return defaultRunnerCommand(lang)
	}
	if argv, err := gates.SplitCommandArgv(trimmed); err == nil && len(argv) > 0 {
		switch lang {
		case "go":
			var kept []string
			for _, tok := range argv {
				if tok == "./..." {
					continue
				}
				kept = append(kept, quoteShellToken(tok))
			}
			if len(kept) > 0 {
				return strings.Join(kept, " ")
			}
		case "rust":
			var kept []string
			for _, tok := range argv {
				if tok == "--workspace" {
					continue
				}
				kept = append(kept, quoteShellToken(tok))
			}
			if len(kept) > 0 {
				return strings.Join(kept, " ")
			}
		}
	}
	if lang == "typescript" && (trimmed == "npm test" || trimmed == "pnpm test") {
		return trimmed + " --"
	}
	return trimmed
}

func fullSuiteFallbackCommand(lang, baseRunnerCmd, runnerPrefix string, allTests []string) string {
	trimmed := strings.TrimSpace(baseRunnerCmd)
	if lang == "rust" {
		if trimmed != "" {
			return trimmed
		}
		return defaultRunnerCommand("rust")
	}
	if trimmed != "" {
		if argv, err := gates.SplitCommandArgv(trimmed); err == nil {
			if slices.Contains(argv, "./...") || slices.Contains(argv, "--workspace") {
				return trimmed
			}
		}
		if trimmed == "npm test" || trimmed == "pnpm test" || trimmed == "yarn test" {
			return trimmed
		}
	}
	if len(allTests) > 0 {
		return runnerPrefix + " " + strings.Join(allTests, " ")
	}
	return trimmed
}

func isCodeFileForLanguage(lang, relSlash string) bool {
	ext := strings.ToLower(path.Ext(relSlash))
	switch lang {
	case "go":
		return ext == ".go"
	case "python":
		return ext == ".py"
	case "typescript":
		return ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".mjs"
	case "rust":
		return ext == ".rs"
	default:
		return false
	}
}

func allTestNodes(g *Graph) []string {
	var all []string
	for id, n := range g.Nodes {
		if n.HasTests {
			all = append(all, id)
		}
	}
	sort.Strings(all)
	return all
}

func withDurationEstimate(g *Graph, result SelectionResult) SelectionResult {
	if g == nil || g.Workspace == "" || len(result.SelectedTests) == 0 {
		return result
	}
	p90ByNode := readP90DurationsByNode(g)
	var total float64
	for _, nodeID := range result.SelectedTests {
		total += p90ByNode[nodeID]
	}
	result.EstimatedDurationSumP90Ms = total
	return result
}

func readP90DurationsByNode(g *Graph) map[string]float64 {
	p90ByNode := make(map[string]float64)
	if g == nil || g.Workspace == "" {
		return p90ByNode
	}
	rawPath := filepath.Join(g.Workspace, ".gsd", "runtime", "test-durations.tsv")
	raw, _, err := safefs.ReadContainedReviewFile(g.Workspace, rawPath, 8<<20)
	if err != nil {
		return p90ByNode
	}

	packageToNode := make(map[string]string, len(g.Nodes)*2)
	for id, node := range g.Nodes {
		packageToNode[id] = id
		if node.ImportPath != "" {
			packageToNode[node.ImportPath] = id
		}
		if id == "./..." && node.ImportPath != "" {
			packageToNode["."] = id
		}
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimRight(scanner.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == '\t' })
		if len(fields) < 5 || fields[0] == "package" {
			continue
		}
		p90, parseErr := strconv.ParseFloat(fields[2], 64)
		if parseErr != nil || p90 < 0 {
			continue
		}
		if nodeID, ok := packageToNode[fields[0]]; ok {
			p90ByNode[nodeID] = p90
		}
	}
	return p90ByNode
}

func selectedTargetDurations(g *Graph, sel SelectionResult) map[string]float64 {
	durations := make(map[string]float64)
	if g == nil {
		return durations
	}
	selected := make(map[string]struct{}, len(sel.SelectedTests))
	for _, nodeID := range sel.SelectedTests {
		selected[nodeID] = struct{}{}
	}
	for nodeID, duration := range readP90DurationsByNode(g) {
		if _, ok := selected[nodeID]; ok && usableHistoryDuration(duration) {
			durations[nodeID] = duration
		}
	}
	for _, record := range g.ExecutionLog {
		for nodeID, duration := range record.PackageDurationsMs {
			if _, ok := selected[nodeID]; !ok || !usableHistoryDuration(duration) {
				continue
			}
			if previous, ok := durations[nodeID]; !ok || duration > previous {
				durations[nodeID] = duration
			}
		}
	}
	return durations
}

// usableHistoryDuration reports whether an untrusted recorded duration can take
// part in the max-merge: a NaN or infinite value would otherwise win or block
// every later comparison and silently discard valid history.
func usableHistoryDuration(duration float64) bool {
	return !math.IsNaN(duration) && !math.IsInf(duration, 0) && duration > 0
}

// SelectImpacted resolves the transitive reverse-dependency closure and impacted test targets
// for the given touchedFiles (merged with cumulative shipment touches when cumulative is true).
func SelectImpacted(g *Graph, touchedFiles []string, cumulative bool, baseRunnerCmd string) SelectionResult {
	var combined []string
	if cumulative {
		combined = append(combined, g.TouchedFiles...)
	}
	for _, f := range touchedFiles {
		norm := normalizeRelPath(f)
		if norm != "" {
			combined = append(combined, norm)
		}
	}
	combined = uniqueSorted(combined)
	if cumulative {
		g.TouchedFiles = combined
	}

	allTests := allTestNodes(g)
	runnerPrefix := normalizeBaseRunner(g.Language, baseRunnerCmd)
	collectDirs := func(nodeIDs []string) []string {
		var dirs []string
		for _, id := range nodeIDs {
			if n, ok := g.Nodes[id]; ok && n.Dir != "" {
				dirs = append(dirs, n.Dir)
			}
		}
		return uniqueSorted(dirs)
	}

	// 1. Fail-closed check for global dependency/config files
	for _, f := range combined {
		base := path.Base(f)
		if globalTriggerFiles[f] || globalTriggerFiles[base] {
			cmd := fullSuiteFallbackCommand(g.Language, baseRunnerCmd, runnerPrefix, allTests)
			return withDurationEstimate(g, SelectionResult{
				SchemaVersion:     SchemaVersion,
				ShipmentID:        g.ShipmentID,
				Language:          g.Language,
				TouchedFiles:      combined,
				ImpactedNodes:     allTests,
				ImpactedDirs:      collectDirs(allTests),
				SelectedTests:     allTests,
				SkippedTests:      []string{},
				TotalTestTargets:  len(allTests),
				ReductionRatio:    0,
				FullSuiteFallback: true,
				FallbackReason:    fmt.Sprintf("GLOBAL_DEPENDENCY_CHANGED: %s", f),
				NoTestsImpacted:   len(allTests) == 0,
				Command:           cmd,
			})
		}
	}

	// 2. Map touched files to starting graph nodes and artifact-edge contract targets
	edges := g.ArtifactEdges
	if len(edges) == 0 && g.Workspace != "" {
		if loadedEdges, eErr := resolveArtifactEdges(g.Workspace, g.Nodes); eErr == nil {
			edges = loadedEdges
		}
	}
	var startNodes []string
	directArtifactNodes := map[string]bool{}
	for _, f := range combined {
		matchedEdgeTargets := 0
		for _, edge := range edges {
			if matchArtifactGlob(edge.Glob, f) {
				for _, targetID := range edge.Targets {
					if _, exists := g.Nodes[targetID]; exists {
						matchedEdgeTargets++
						if edge.Transitive {
							startNodes = append(startNodes, targetID)
						} else {
							directArtifactNodes[targetID] = true
						}
					}
				}
			}
		}
		if f == ".gsd/config.yaml" && matchedEdgeTargets == 0 {
			cmd := fullSuiteFallbackCommand(g.Language, baseRunnerCmd, runnerPrefix, allTests)
			return withDurationEstimate(g, SelectionResult{
				SchemaVersion:     SchemaVersion,
				ShipmentID:        g.ShipmentID,
				Language:          g.Language,
				TouchedFiles:      combined,
				ImpactedNodes:     allTests,
				ImpactedDirs:      collectDirs(allTests),
				SelectedTests:     allTests,
				SkippedTests:      []string{},
				TotalTestTargets:  len(allTests),
				ReductionRatio:    0,
				FullSuiteFallback: true,
				FallbackReason:    fmt.Sprintf("GLOBAL_DEPENDENCY_CHANGED: %s", f),
				NoTestsImpacted:   len(allTests) == 0,
				Command:           cmd,
			})
		}
		if !isCodeFileForLanguage(g.Language, f) {
			continue
		}
		var nodeID string
		if g.Language == "go" {
			dir := path.Dir(f)
			nodeID = goNodeIDForDir(dir)
		} else {
			nodeID = f
		}
		if _, exists := g.Nodes[nodeID]; !exists {
			cmd := fullSuiteFallbackCommand(g.Language, baseRunnerCmd, runnerPrefix, allTests)
			return withDurationEstimate(g, SelectionResult{
				SchemaVersion:     SchemaVersion,
				ShipmentID:        g.ShipmentID,
				Language:          g.Language,
				TouchedFiles:      combined,
				ImpactedNodes:     allTests,
				ImpactedDirs:      collectDirs(allTests),
				SelectedTests:     allTests,
				SkippedTests:      []string{},
				TotalTestTargets:  len(allTests),
				ReductionRatio:    0,
				FullSuiteFallback: true,
				FallbackReason:    fmt.Sprintf("UNMAPPED_CODE_FILE: %s", f),
				NoTestsImpacted:   len(allTests) == 0,
				Command:           cmd,
			})
		}
		startNodes = append(startNodes, nodeID)
	}
	startNodes = uniqueSorted(startNodes)

	// 3. BFS over DependedBy (reverse dependency edges), merged with direct artifact-edge targets
	visited := make(map[string]bool, len(startNodes)+len(directArtifactNodes))
	queue := append([]string{}, startNodes...)
	for _, s := range startNodes {
		visited[s] = true
	}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		n, ok := g.Nodes[curr]
		if !ok {
			continue
		}
		for _, depBy := range n.DependedBy {
			if !visited[depBy] {
				visited[depBy] = true
				queue = append(queue, depBy)
			}
		}
	}
	for directID := range directArtifactNodes {
		visited[directID] = true
		if dn, ok := g.Nodes[directID]; ok && !dn.HasTests {
			expQ := []string{directID}
			for len(expQ) > 0 {
				curr := expQ[0]
				expQ = expQ[1:]
				cn, exists := g.Nodes[curr]
				if !exists {
					continue
				}
				for _, depBy := range cn.DependedBy {
					if !visited[depBy] {
						visited[depBy] = true
						if depNode, dOk := g.Nodes[depBy]; dOk && !depNode.HasTests {
							expQ = append(expQ, depBy)
						}
					}
				}
			}
		}
	}

	var impactedNodes, selectedTests, skippedTests []string
	for id := range visited {
		impactedNodes = append(impactedNodes, id)
	}
	sort.Strings(impactedNodes)

	for _, testID := range allTests {
		if visited[testID] {
			selectedTests = append(selectedTests, testID)
		} else {
			skippedTests = append(skippedTests, testID)
		}
	}
	if selectedTests == nil {
		selectedTests = []string{}
	}
	if skippedTests == nil {
		skippedTests = []string{}
	}
	if impactedNodes == nil {
		impactedNodes = []string{}
	}

	total := len(allTests)
	var ratio float64
	if total > 0 {
		ratio = float64(len(skippedTests)) / float64(total)
	}

	cmd := ""
	noTests := len(selectedTests) == 0
	if !noTests {
		if g.Language == "rust" {
			// Cargo treats bare .rs paths (`cargo test src/lib.rs`) as test-name substring filters,
			// which would exit 0 with 0 tests run. Run the configured full Cargo suite whenever at
			// least one Rust test node is impacted, while still skipping when NoTestsImpacted is true.
			cmd = fullSuiteFallbackCommand("rust", baseRunnerCmd, runnerPrefix, nil)
		} else {
			cmd = runnerPrefix + " " + strings.Join(selectedTests, " ")
		}
	}

	g.ImpactedNodes = impactedNodes
	g.SelectedTests = selectedTests

	return withDurationEstimate(g, SelectionResult{
		SchemaVersion:     SchemaVersion,
		ShipmentID:        g.ShipmentID,
		Language:          g.Language,
		TouchedFiles:      combined,
		ImpactedNodes:     impactedNodes,
		ImpactedDirs:      collectDirs(impactedNodes),
		SelectedTests:     selectedTests,
		SkippedTests:      skippedTests,
		TotalTestTargets:  total,
		ReductionRatio:    ratio,
		FullSuiteFallback: false,
		NoTestsImpacted:   noTests,
		Command:           cmd,
	})
}

// DiscoverChangedAndUntrackedFiles discovers files modified relative to ref AND any
// untracked working-tree files so newly created files during a task are never missed.
func DiscoverChangedAndUntrackedFiles(workspace, ref string) ([]string, error) {
	changed, err := gates.DiscoverChangedFilesStrict(workspace, false, ref)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		return changed, nil
	}
	working, err := gates.DiscoverChangedFilesStrict(workspace, false, "")
	if err != nil {
		return nil, err
	}
	combined := append(append([]string{}, changed...), working...)
	return uniqueSorted(combined), nil
}

// RunSelective builds/loads the shipment graph, selects impacted tests for explicitFiles (or git diff vs baseRef),
// executes the selective test command, appends a RunRecord, and saves the updated shipment graph.
func RunSelective(workspace, shipmentID, baseRef string, explicitFiles []string, cumulative bool, baseRunnerCmd string) (*RunResult, error) {
	return runSelectiveSinceContextWithPolicy(
		context.Background(), workspace, shipmentID, baseRef, "", explicitFiles, cumulative, baseRunnerCmd,
		defaultTimeoutPolicy(), procexec.ExecFixedArgv,
	)
}

// RunSelectiveSince is like RunSelective, but when sinceRef is non-empty it computes the
// incremental git diff + untracked files against sinceRef without overwriting g.BaseRef.
func RunSelectiveSince(workspace, shipmentID, baseRef, sinceRef string, explicitFiles []string, cumulative bool, baseRunnerCmd string) (*RunResult, error) {
	return runSelectiveSinceContextWithPolicy(
		context.Background(), workspace, shipmentID, baseRef, sinceRef, explicitFiles, cumulative, baseRunnerCmd,
		defaultTimeoutPolicy(), procexec.ExecFixedArgv,
	)
}

// RunSelectiveSinceContext is RunSelectiveSince with caller-controlled cancellation.
// Test commands execute directly through a fixed-argv allowlist; no shell is involved.
func RunSelectiveSinceContext(ctx context.Context, workspace, shipmentID, baseRef, sinceRef string, explicitFiles []string, cumulative bool, baseRunnerCmd string) (*RunResult, error) {
	return runSelectiveSinceContextWithPolicy(
		ctx, workspace, shipmentID, baseRef, sinceRef, explicitFiles, cumulative, baseRunnerCmd,
		defaultTimeoutPolicy(), procexec.ExecFixedArgv,
	)
}

func runSelectiveSinceContext(
	ctx context.Context,
	workspace, shipmentID, baseRef, sinceRef string,
	explicitFiles []string,
	cumulative bool,
	baseRunnerCmd string,
	run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error),
) (*RunResult, error) {
	return runSelectiveSinceContextWithPolicy(
		ctx, workspace, shipmentID, baseRef, sinceRef, explicitFiles, cumulative, baseRunnerCmd,
		defaultTimeoutPolicy(), run,
	)
}

func runSelectiveSinceContextWithPolicy(
	ctx context.Context,
	workspace, shipmentID, baseRef, sinceRef string,
	explicitFiles []string,
	cumulative bool,
	baseRunnerCmd string,
	policy timeoutPolicy,
	run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error),
) (*RunResult, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context is required")
	}
	g, err := Build(workspace, shipmentID, baseRef)
	if err != nil {
		return nil, err
	}

	touched := append([]string{}, explicitFiles...)
	if len(touched) == 0 {
		if _, statErr := os.Stat(filepath.Join(g.Workspace, ".git")); statErr != nil {
			return nil, fmt.Errorf("workspace %q is not a git repository: %w", g.Workspace, statErr)
		}
		ref := sinceRef
		if ref == "" {
			ref = baseRef
		}
		if ref == "" {
			ref = g.BaseRef
		}
		var dErr error
		touched, dErr = DiscoverChangedAndUntrackedFiles(g.Workspace, ref)
		if dErr != nil {
			return nil, fmt.Errorf("discover changed files: %w", dErr)
		}
	}

	selectCumulative := cumulative && sinceRef == ""
	sel := SelectImpacted(g, touched, selectCumulative, baseRunnerCmd)
	if cumulative && len(sel.TouchedFiles) > 0 {
		g.TouchedFiles = uniqueSorted(append(g.TouchedFiles, sel.TouchedFiles...))
	}
	res := &RunResult{
		Selection: sel,
	}

	if sel.NoTestsImpacted || sel.Command == "" {
		res.Executed = false
		res.Passed = true
		res.ExitCode = 0
		if gp, sErr := Save(g); sErr == nil {
			res.GraphPath = gp
		}
		return res, nil
	}

	argv, err := gates.SplitCommandArgv(sel.Command)
	if err != nil || len(argv) == 0 {
		return nil, fmt.Errorf("invalid selective test command %q: %v", sel.Command, err)
	}
	argv, runnerAllowlist, err := resolveSelectiveRunner(argv)
	if err != nil {
		return nil, err
	}

	start := time.Now()
	env := gates.SanitizedGitEnv()
	if ceiling, ok := os.LookupEnv("GIT_CEILING_DIRECTORIES"); ok && ceiling != "" {
		env = append(env, "GIT_CEILING_DIRECTORIES="+ceiling)
	}
	execSpec := procexec.ExecSpec{
		Allowlist:      runnerAllowlist,
		Argv:           argv,
		Dir:            g.Workspace,
		Env:            env,
		MaxOutputBytes: 16 << 20,
		WorkspaceRoot:  g.Workspace,
	}
	runAttempt := func(attemptCtx context.Context) (procexec.ExecResult, error) {
		return run(attemptCtx, execSpec)
	}
	inputs, err := budgetInputsFromHistory(sel.SelectedTests, selectedTargetDurations(g, sel), policy)
	if err != nil {
		return nil, fmt.Errorf("execute selective tests: plan timeout budget: %w", err)
	}
	plan, err := planBudgets(inputs, policy)
	if err != nil {
		return nil, fmt.Errorf("execute selective tests: plan timeout budget: %w", err)
	}
	execResult, decision, execErr := runWithBudget(ctx, plan, runAttempt)
	durMs := float64(time.Since(start).Microseconds()) / 1000.0
	res.TimeoutDecision = decision
	res.DurationMs = durMs
	if execErr != nil {
		if errors.Is(execErr, ErrTestBudgetExhausted) {
			res.Executed = true
			res.Passed = false
			g.ExecutionLog = append(g.ExecutionLog, RunRecord{
				Timestamp:       time.Now().UTC().Format(time.RFC3339),
				TouchedFiles:    sel.TouchedFiles,
				SelectedTests:   sel.SelectedTests,
				Command:         sel.Command,
				DurationMs:      durMs,
				TimedOut:        true,
				Completed:       false,
				TimeoutDecision: boundedTimeoutDecision(decision),
			})
			wrapped := fmt.Errorf("execute selective tests: %w", execErr)
			gp, saveErr := Save(g)
			if saveErr != nil {
				return res, errors.Join(wrapped, fmt.Errorf("save timed-out selective test record: %w", saveErr))
			}
			res.GraphPath = gp
			return res, wrapped
		}
		return nil, fmt.Errorf("execute selective tests: %w", execErr)
	}
	exitCode := execResult.ExitCode
	passed := exitCode == 0
	packageDurations := parsePackageDurations(g, execResult.Stdout, execResult.Stderr)

	res.Executed = true
	res.Passed = passed
	res.ExitCode = exitCode
	res.Stdout = string(execResult.Stdout)
	res.Stderr = string(execResult.Stderr)
	res.DurationMs = durMs

	g.ExecutionLog = append(g.ExecutionLog, RunRecord{
		Timestamp:          time.Now().UTC().Format(time.RFC3339),
		TouchedFiles:       sel.TouchedFiles,
		SelectedTests:      sel.SelectedTests,
		Command:            sel.Command,
		Passed:             passed,
		ExitCode:           exitCode,
		DurationMs:         durMs,
		Completed:          true,
		PackageDurationsMs: packageDurations,
		TimeoutDecision:    boundedTimeoutDecision(decision),
	})

	if gp, sErr := Save(g); sErr == nil {
		res.GraphPath = gp
	}
	return res, nil
}

func boundedTimeoutDecision(decision *TimeoutDecision) *TimeoutDecision {
	if decision == nil {
		return nil
	}
	clone := *decision
	clone.BudgetsMs = append([]int64(nil), decision.BudgetsMs...)
	if len(clone.BudgetsMs) > 8 {
		clone.BudgetsMs = clone.BudgetsMs[:8]
	}
	clone.Attempts = min(max(clone.Attempts, 0), 8)
	return &clone
}

func resolveSelectiveRunner(argv []string) ([]string, []string, error) {
	allowedNames := []string{"go", "pytest", "npx", "npm", "pnpm", "yarn", "cargo"}
	if len(argv) == 0 {
		return nil, nil, fmt.Errorf("%w: empty runner argv", procexec.ErrExecNotAllowed)
	}
	name := strings.ToLower(filepath.Base(argv[0]))
	name = strings.TrimSuffix(name, ".exe")
	if !slices.Contains(allowedNames, name) {
		return nil, nil, fmt.Errorf("%w: runner %q", procexec.ErrExecNotAllowed, argv[0])
	}
	if !filepath.IsAbs(argv[0]) && strings.ContainsAny(argv[0], `/\`) {
		return nil, nil, fmt.Errorf("%w: relative runner path %q", procexec.ErrExecNotAllowed, argv[0])
	}
	resolved, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, nil, fmt.Errorf("%w: runner %q is unavailable: %v", procexec.ErrExecNotAllowed, argv[0], err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve runner %q: %w", argv[0], err)
	}
	resolvedArgv := append([]string(nil), argv...)
	resolvedArgv[0] = abs
	return resolvedArgv, []string{abs}, nil
}

func parsePackageDurations(g *Graph, streams ...[]byte) map[string]float64 {
	if g == nil {
		return map[string]float64{}
	}
	importPathToNode := make(map[string]string, len(g.Nodes)*2)
	for id, node := range g.Nodes {
		importPathToNode[id] = id
		if node.ImportPath != "" {
			importPathToNode[node.ImportPath] = id
		}
	}
	if g.ModulePath != "" {
		if id, ok := importPathToNode[g.ModulePath]; ok {
			importPathToNode["."] = id
		}
	}
	durations := make(map[string]float64)
	for _, stream := range streams {
		scanner := bufio.NewScanner(bytes.NewReader(stream))
		scanner.Buffer(make([]byte, 4096), 16<<20)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			match := goPackageTimingRe.FindStringSubmatch(line)
			if len(match) != 3 {
				continue
			}
			seconds, err := strconv.ParseFloat(match[2], 64)
			if err != nil || seconds < 0 {
				continue
			}
			nodeID, ok := importPathToNode[match[1]]
			if !ok {
				continue
			}
			durations[nodeID] = seconds * 1000
		}
	}
	return durations
}
