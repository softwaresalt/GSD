// Package par implements PAR-* cross-surface golden parity detectors, starting with PAR-01.
package par

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/backlogsuf"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/version"
)

// Identity constants for PAR-01.
const (
	DetectorID  = "PAR-01"
	Domain      = "cross_surface_parity"
	Version     = "1.0.0"
	Category    = "agent_surface"
	Description = "Validates cross-surface golden parity across .gsd/harness-manifest.yaml template-to-mirror enumeration, .mcp.json vs. ops.DefaultRegistry().ProjectionAllowlist(), and .gsd/backlog-registry.yaml operation/parameter/template parity."
)

// TargetGlobs lists workspace-relative path patterns monitored by PAR-01.
var TargetGlobs = []string{
	".gsd/**",
	".gsd/harness-manifest.yaml",
	".gsd/backlog-registry.yaml",
	".mcp.json",
	"templates/**",
	".github/**",
	"internal/ops/**",
	"internal/backlogsuf/**",
	"internal/cli/**",
	"internal/checkpoint/**",
}

var (
	parPlaceholderRe        = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)
	canonicalMCPTools       = []string{"checkpoint_scan", "review_record-result", "review_recover-recording"}
	parTriggerPrefixes      = []string{".gsd/", "templates/", ".github/", "internal/ops/", "internal/backlogsuf/", "internal/cli/", "internal/checkpoint/"}
	parTriggerExactPath     = ".mcp.json"
	projectionAllowlistFunc = func() []string { return ops.DefaultRegistry().ProjectionAllowlist() }
)

type parManifest struct {
	Artifacts []parManifestArtifact `yaml:"artifacts"`
}

type parManifestArtifact struct {
	Path     string `yaml:"path"`
	Template string `yaml:"template"`
}

type parTemplateSource struct {
	bundle        *bundle.Bundle
	templatesRoot string
}

func (s *parTemplateSource) close() {
	if s != nil && s.bundle != nil {
		_ = s.bundle.Close()
	}
}

func (s *parTemplateSource) hasTemplate(tmplSub string) (bool, error) {
	if s == nil {
		return false, nil
	}
	cleanSub := path.Clean(strings.TrimPrefix(filepath.ToSlash(tmplSub), "/"))
	if cleanSub == "." || cleanSub == ".." || strings.HasPrefix(cleanSub, "../") || strings.Contains(tmplSub, "\\") || filepath.IsAbs(tmplSub) {
		return false, fmt.Errorf("template path %q escapes templates/", tmplSub)
	}
	if s.bundle != nil && s.bundle.IsZip() {
		return s.bundle.Exists("templates/" + cleanSub), nil
	}
	base := s.templatesRoot
	if base == "" && s.bundle != nil {
		base = filepath.Join(s.bundle.SourcePath(), "templates")
	}
	resolved, err := ops.ResolveContainedPath(base, cleanSub)
	if err != nil {
		return false, err
	}
	info, serr := os.Stat(resolved)
	return serr == nil && info.Mode().IsRegular(), nil
}

func (s *parTemplateSource) readTemplateFile(relUnderTemplates string) ([]byte, bool, error) {
	if s == nil {
		return nil, false, nil
	}
	cleanSub := path.Clean(strings.TrimPrefix(filepath.ToSlash(relUnderTemplates), "/"))
	if cleanSub == "." || cleanSub == ".." || strings.HasPrefix(cleanSub, "../") || strings.Contains(relUnderTemplates, "\\") || filepath.IsAbs(relUnderTemplates) {
		return nil, false, fmt.Errorf("template path %q escapes templates/", relUnderTemplates)
	}
	if s.bundle != nil && s.bundle.IsZip() {
		rel := "templates/" + cleanSub
		if !s.bundle.Exists(rel) {
			return nil, false, nil
		}
		data, err := s.bundle.ReadFile(rel)
		return data, err == nil, err
	}
	base := s.templatesRoot
	if base == "" && s.bundle != nil {
		base = filepath.Join(s.bundle.SourcePath(), "templates")
	}
	resolved, err := ops.ResolveContainedPath(base, cleanSub)
	if err != nil {
		return nil, false, err
	}
	data, rerr := os.ReadFile(resolved)
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return nil, false, nil
		}
		return nil, false, rerr
	}
	return data, true, nil
}

func openParExternalCandidate(cand string) (*parTemplateSource, []detectors.DetectorFinding) {
	cand = strings.TrimSpace(cand)
	if cand == "" {
		return nil, nil
	}
	if strings.HasSuffix(strings.ToLower(cand), ".zip") {
		if !bundle.IsZipPath(cand) {
			return nil, []detectors.DetectorFinding{
				parFinding(fmt.Sprintf("External GSD bundle archive %q does not exist or is not a regular .zip file", cand), []string{".gsd/harness-manifest.yaml"}, "Install a valid GSD bundle archive at the configured path."),
			}
		}
		validZip, err := bundle.ValidateDirectArchiveForVersion(cand, version.Version)
		if err != nil {
			return nil, []detectors.DetectorFinding{
				parFinding(fmt.Sprintf("External GSD bundle archive %q failed version/manifest validation: %v", cand, err), []string{".gsd/harness-manifest.yaml"}, "Install a matching GSD bundle version."),
			}
		}
		b, err := bundle.Open(validZip)
		if err != nil {
			return nil, []detectors.DetectorFinding{
				parFinding(fmt.Sprintf("Failed to open external GSD bundle %q: %v", cand, err), []string{".gsd/harness-manifest.yaml"}, "Ensure the GSD bundle archive is readable and valid."),
			}
		}
		return &parTemplateSource{bundle: b}, nil
	}
	if tmplDir, err := ops.ResolveContainedPath(cand, "templates"); err == nil {
		if info, serr := os.Stat(tmplDir); serr == nil && info.IsDir() {
			return &parTemplateSource{templatesRoot: tmplDir}, nil
		}
	}
	for _, dir := range []string{cand, filepath.Join(cand, ".gsd")} {
		zipPath, err := bundle.ResolveArchiveForVersion(dir, version.Version)
		if err != nil {
			return nil, []detectors.DetectorFinding{
				parFinding(fmt.Sprintf("External GSD bundle resolution in %q failed: %v", dir, err), []string{".gsd/harness-manifest.yaml"}, "Install a matching GSD bundle version or repair runtime-manifest.json."),
			}
		}
		if zipPath != "" {
			b, berr := bundle.Open(zipPath)
			if berr != nil {
				return nil, []detectors.DetectorFinding{
					parFinding(fmt.Sprintf("Failed to open resolved GSD bundle %q: %v", zipPath, berr), []string{".gsd/harness-manifest.yaml"}, "Ensure the resolved GSD bundle archive is readable and valid."),
				}
			}
			return &parTemplateSource{bundle: b}, nil
		}
	}
	return nil, nil
}

func isRegularNonLinkedMarker(tmplDir, marker string) bool {
	cur := tmplDir
	parts := strings.Split(marker, "/")
	for i, seg := range parts {
		cur = filepath.Join(cur, seg)
		if backlogroot.IsSymlinkOrReparsePoint(cur) {
			return false
		}
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return false
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return false
			}
		} else if !info.Mode().IsRegular() {
			return false
		}
	}
	resolved, err := ops.ResolveContainedPath(tmplDir, marker)
	if err != nil {
		return false
	}
	info, err := os.Lstat(resolved)
	return err == nil && !backlogroot.IsSymlinkOrReparsePoint(resolved) && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && info.Mode().IsRegular()
}

// IsGSDEngineTemplatesRoot reports whether tmplDir contains canonical GSD engine template markers
// as regular, non-symlink/non-reparse files.
func IsGSDEngineTemplatesRoot(tmplDir string) bool {
	if strings.TrimSpace(tmplDir) == "" {
		return false
	}
	dirInfo, err := os.Lstat(tmplDir)
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(tmplDir) || dirInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !dirInfo.IsDir() {
		return false
	}
	markers := []string{
		"harness-config.yaml.tmpl",
		"foundation/AGENTS.md.tmpl",
		"backlog/registries/backlogit.registry.yaml",
	}
	for _, marker := range markers {
		if isRegularNonLinkedMarker(tmplDir, marker) {
			return true
		}
	}
	return false
}

// par01ResolveTemplateRoot resolves the template/registry source: in-workspace templates/ first
// when it passes IsGSDEngineTemplatesRoot, then ctx.DetectorMetadata["gsd_home"], ctx.GSDHome,
// GSD_HOME, <ws>/.gsd (via ResolveArchiveForVersion only), and version.HomeE().
func par01ResolveTemplateRoot(ctx detectors.DetectorContext) (*parTemplateSource, []detectors.DetectorFinding) {
	root := ctx.WorkspaceRoot
	rawTmplDir := filepath.Join(root, "templates")
	if !backlogroot.IsSymlinkOrReparsePoint(rawTmplDir) {
		if linfo, lerr := os.Lstat(rawTmplDir); lerr == nil && linfo.IsDir() && linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
			if tmplDir, terr := ops.ResolveContainedPath(root, "templates"); terr == nil && IsGSDEngineTemplatesRoot(tmplDir) {
				return &parTemplateSource{templatesRoot: tmplDir}, nil
			}
		}
	}

	if ctx.DetectorMetadata != nil {
		if rawHome, exists := ctx.DetectorMetadata["gsd_home"]; exists {
			if homeStr, ok := rawHome.(string); ok && strings.TrimSpace(homeStr) != "" {
				return openParExternalCandidate(homeStr)
			}
		}
	}

	if strings.TrimSpace(ctx.GSDHome) != "" {
		return openParExternalCandidate(ctx.GSDHome)
	}

	if envHome := strings.TrimSpace(os.Getenv("GSD_HOME")); envHome != "" {
		return openParExternalCandidate(envHome)
	}

	if wsGsdDir, err := ops.ResolveContainedPath(root, ".gsd"); err == nil {
		if info, serr := os.Stat(wsGsdDir); serr == nil && info.IsDir() {
			zipPath, rerr := bundle.ResolveArchiveForVersion(wsGsdDir, version.Version)
			if rerr != nil {
				return nil, []detectors.DetectorFinding{
					parFinding(fmt.Sprintf("Workspace .gsd bundle resolution failed: %v", rerr), []string{".gsd/harness-manifest.yaml"}, "Install a matching gsd-assets bundle for the current gsd version or repair .gsd/runtime-manifest.json."),
				}
			}
			if zipPath != "" {
				b, berr := bundle.Open(zipPath)
				if berr != nil {
					return nil, []detectors.DetectorFinding{
						parFinding(fmt.Sprintf("Failed to open workspace .gsd bundle %q: %v", zipPath, berr), []string{".gsd/harness-manifest.yaml"}, "Ensure the workspace bundle archive is readable and valid."),
					}
				}
				return &parTemplateSource{bundle: b}, nil
			}
		}
	}

	homePath, hErr := version.HomeE()
	if hErr != nil {
		return nil, []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("GSD home bundle resolution failed: %v", hErr), []string{".gsd/harness-manifest.yaml"}, "Ensure GSD_HOME or .gsd runtime bundle matches the current gsd version."),
		}
	}
	if homePath != "" && homePath != "." {
		return openParExternalCandidate(homePath)
	}
	return nil, nil
}

// Detect executes PAR-01 against ctx.
func Detect(ctx detectors.DetectorContext) []detectors.DetectorFinding {
	root := ctx.WorkspaceRoot
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	if !par01Triggered(ctx) {
		return nil
	}
	src, srcFindings := par01ResolveTemplateRoot(ctx)
	if src != nil {
		defer src.close()
	}
	var findings []detectors.DetectorFinding
	findings = append(findings, srcFindings...)
	findings = append(findings, checkManifestParity(root, src)...)
	findings = append(findings, checkMCPParity(root)...)
	findings = append(findings, checkBacklogRegistryParity(root, src)...)
	return findings
}

func par01Triggered(ctx detectors.DetectorContext) bool {
	if len(ctx.TargetFiles) == 0 {
		return true
	}
	absRoot, err := filepath.Abs(ctx.WorkspaceRoot)
	if err != nil {
		absRoot = ctx.WorkspaceRoot
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}
	for _, tf := range ctx.TargetFiles {
		p := tf
		if filepath.IsAbs(p) {
			if rel, rerr := filepath.Rel(absRoot, p); rerr == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			} else if rel, rerr := filepath.Rel(realRoot, p); rerr == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			}
		}
		p = strings.TrimPrefix(filepath.ToSlash(p), "./")
		if p == parTriggerExactPath {
			return true
		}
		for _, prefix := range parTriggerPrefixes {
			if strings.HasPrefix(p, prefix) || p == strings.TrimSuffix(prefix, "/") {
				return true
			}
		}
	}
	return false
}

func parFinding(summary string, artifacts []string, rec string) detectors.DetectorFinding {
	return detectors.DetectorFinding{
		DetectorID:        DetectorID,
		Category:          Category,
		Severity:          "high",
		Summary:           summary,
		AffectedArtifacts: artifacts,
		Recommendation:    rec,
		RemediationType:   "manual",
		Confidence:        1.0,
		BlastRadius:       "medium",
	}
}

func checkManifestParity(root string, src *parTemplateSource) []detectors.DetectorFinding {
	manifestPath, err := ops.ResolveContainedPath(root, ".gsd/harness-manifest.yaml")
	if err != nil {
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Manifest path escapes workspace root: %v", err), []string{".gsd/harness-manifest.yaml"}, "Ensure .gsd/harness-manifest.yaml is a contained regular file."),
		}
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Failed to read .gsd/harness-manifest.yaml: %v", err), []string{".gsd/harness-manifest.yaml"}, "Ensure .gsd/harness-manifest.yaml is readable."),
		}
	}
	var m parManifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Malformed .gsd/harness-manifest.yaml: %v", err), []string{".gsd/harness-manifest.yaml"}, "Fix YAML syntax in .gsd/harness-manifest.yaml."),
		}
	}

	var findings []detectors.DetectorFinding
	for _, art := range m.Artifacts {
		artPath := strings.TrimSpace(art.Path)
		if artPath == "" {
			findings = append(findings, parFinding("Manifest artifact entry is missing a path", []string{".gsd/harness-manifest.yaml"}, "Populate path for every artifact in .gsd/harness-manifest.yaml."))
			continue
		}
		resolvedArt, rerr := ops.ResolveContainedPath(root, artPath)
		if rerr != nil {
			findings = append(findings, parFinding(
				fmt.Sprintf("Manifest artifact %q escapes workspace root: %v", artPath, rerr),
				[]string{artPath, ".gsd/harness-manifest.yaml"},
				"Use a contained workspace-relative path in .gsd/harness-manifest.yaml.",
			))
			continue
		}
		if info, serr := os.Stat(resolvedArt); serr != nil || !info.Mode().IsRegular() {
			findings = append(findings, parFinding(
				fmt.Sprintf("Manifest artifact %q does not exist as a regular file on disk", artPath),
				[]string{artPath, ".gsd/harness-manifest.yaml"},
				"Install the missing artifact or remove its stale entry from .gsd/harness-manifest.yaml.",
			))
		}
		tmpl := strings.TrimSpace(art.Template)
		if src != nil && strings.HasSuffix(tmpl, ".tmpl") {
			tmplSub := strings.TrimPrefix(filepath.ToSlash(tmpl), "templates/")
			tmplRel := "templates/" + tmplSub
			exists, terr := src.hasTemplate(tmplSub)
			if terr != nil {
				findings = append(findings, parFinding(
					fmt.Sprintf("Manifest template %q for %q escapes templates/: %v", tmpl, artPath, terr),
					[]string{tmplRel, artPath, ".gsd/harness-manifest.yaml"},
					"Ensure template paths in .gsd/harness-manifest.yaml resolve inside templates/.",
				))
				continue
			}
			if !exists {
				findings = append(findings, parFinding(
					fmt.Sprintf("Manifest source template %q for %q does not exist", tmplRel, artPath),
					[]string{tmplRel, artPath, ".gsd/harness-manifest.yaml"},
					"Restore the missing .tmpl source or update the template reference in .gsd/harness-manifest.yaml.",
				))
			}
		}
	}
	return findings
}

func checkMCPParity(root string) []detectors.DetectorFinding {
	mcpPath, err := ops.ResolveContainedPath(root, ".mcp.json")
	if err != nil {
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf(".mcp.json escapes workspace root: %v", err), []string{".mcp.json"}, "Ensure .mcp.json is a contained regular file."),
		}
	}
	data, err := os.ReadFile(mcpPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Failed to read .mcp.json: %v", err), []string{".mcp.json"}, "Ensure .mcp.json is readable."),
		}
	}
	var doc struct {
		MCPServers map[string]struct {
			Tools []string `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Malformed .mcp.json: %v", err), []string{".mcp.json"}, "Fix JSON syntax in .mcp.json."),
		}
	}
	gsdServer, ok := doc.MCPServers["gsd"]
	if !ok {
		return nil
	}

	expectedSet := make(map[string]bool, len(canonicalMCPTools))
	for _, t := range canonicalMCPTools {
		expectedSet[t] = true
	}
	for _, t := range projectionAllowlistFunc() {
		expectedSet[t] = true
	}
	expected := make([]string, 0, len(expectedSet))
	for t := range expectedSet {
		expected = append(expected, t)
	}
	sort.Strings(expected)

	declaredSet := make(map[string]bool, len(gsdServer.Tools))
	var findings []detectors.DetectorFinding
	for _, tool := range gsdServer.Tools {
		if tool == "*" {
			findings = append(findings, parFinding(
				".mcp.json mcpServers.gsd.tools must not declare wildcard \"*\"",
				[]string{".mcp.json"},
				fmt.Sprintf("Set mcpServers.gsd.tools to the exact projected allowlist: %v.", expected),
			))
			continue
		}
		declaredSet[tool] = true
		if !expectedSet[tool] {
			findings = append(findings, parFinding(
				fmt.Sprintf(".mcp.json mcpServers.gsd.tools includes unprojected tool %q", tool),
				[]string{".mcp.json"},
				fmt.Sprintf("Remove unprojected tool %q or project it via ops.DefaultRegistry() (allowlist: %v).", tool, expected),
			))
		}
	}
	for _, req := range expected {
		if !declaredSet[req] {
			findings = append(findings, parFinding(
				fmt.Sprintf(".mcp.json mcpServers.gsd.tools omits projected operation %q", req),
				[]string{".mcp.json"},
				fmt.Sprintf("Add %q to mcpServers.gsd.tools so it matches ops.DefaultRegistry().ProjectionAllowlist().", req),
			))
		}
	}
	return findings
}

func checkBacklogRegistryParity(root string, src *parTemplateSource) []detectors.DetectorFinding {
	regPath, err := ops.ResolveContainedPath(root, ".gsd/backlog-registry.yaml")
	if err != nil {
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf(".gsd/backlog-registry.yaml escapes workspace root: %v", err), []string{".gsd/backlog-registry.yaml"}, "Ensure .gsd/backlog-registry.yaml is a contained regular file."),
		}
	}
	data, err := os.ReadFile(regPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Failed to read .gsd/backlog-registry.yaml: %v", err), []string{".gsd/backlog-registry.yaml"}, "Ensure .gsd/backlog-registry.yaml is readable."),
		}
	}
	var reg map[string]any
	if err := yaml.Unmarshal(data, &reg); err != nil {
		return []detectors.DetectorFinding{
			parFinding(fmt.Sprintf("Malformed .gsd/backlog-registry.yaml: %v", err), []string{".gsd/backlog-registry.yaml"}, "Fix YAML syntax in .gsd/backlog-registry.yaml."),
		}
	}

	var findings []detectors.DetectorFinding
	for _, msg := range backlogsuf.RegistryCLISurfaceErrors(reg, nil) {
		findings = append(findings, parFinding(
			fmt.Sprintf("Backlog registry CLI surface error: %s", msg),
			[]string{".gsd/backlog-registry.yaml"},
			"Align .gsd/backlog-registry.yaml operation surfaces with the P-012 contract.",
		))
	}

	fmTokens := make(map[string]bool)
	if fm, ok := reg["field_mapping"].(map[string]any); ok {
		for k, v := range fm {
			fmTokens[k] = true
			if s, ok := v.(string); ok && s != "" {
				fmTokens[s] = true
			}
		}
	}

	opsMap, _ := reg["operations"].(map[string]any)
	opNames := make([]string, 0, len(opsMap))
	for k := range opsMap {
		opNames = append(opNames, k)
	}
	sort.Strings(opNames)

	for _, opName := range opNames {
		op, _ := opsMap[opName].(map[string]any)
		mcpTool, _ := op["mcp_tool"].(string)
		cliCmd, _ := op["cli_command"].(string)
		if strings.TrimSpace(mcpTool) == "" && strings.TrimSpace(cliCmd) == "" {
			findings = append(findings, parFinding(
				fmt.Sprintf("Backlog registry operation %q declares neither mcp_tool nor cli_command", opName),
				[]string{".gsd/backlog-registry.yaml"},
				"Declare at least one supported surface (mcp_tool or cli_command) for every operation.",
			))
		}
		if strings.TrimSpace(cliCmd) != "" {
			pTokens := make(map[string]bool)
			if params, ok := op["params"].(map[string]any); ok {
				for pk, pv := range params {
					pTokens[pk] = true
					if s, ok := pv.(string); ok && s != "" {
						pTokens[s] = true
					}
				}
			}
			for _, m := range parPlaceholderRe.FindAllStringSubmatch(cliCmd, -1) {
				ph := strings.TrimSpace(m[1])
				if !pTokens[ph] && !fmTokens[ph] {
					findings = append(findings, parFinding(
						fmt.Sprintf("Backlog registry operation %q cli_command placeholder {{%s}} is missing from params and field_mapping", opName, ph),
						[]string{".gsd/backlog-registry.yaml"},
						fmt.Sprintf("Add %q to operations.%s.params or field_mapping.", ph, opName),
					))
				}
			}
		}
	}

	toolName, _ := reg["tool_name"].(string)
	toolName = strings.TrimSpace(toolName)
	if toolName != "" {
		if strings.ContainsAny(toolName, `/\`) || toolName == "." || toolName == ".." {
			findings = append(findings, parFinding(
				fmt.Sprintf("Backlog registry tool_name %q contains unsafe path characters", toolName),
				[]string{".gsd/backlog-registry.yaml"},
				"Use a plain identifier for tool_name in .gsd/backlog-registry.yaml.",
			))
			return findings
		}
		tmplRel := "templates/backlog/registries/" + toolName + ".registry.yaml"
		if src != nil {
			tmplData, found, terr := src.readTemplateFile("backlog/registries/" + toolName + ".registry.yaml")
			if terr != nil {
				findings = append(findings, parFinding(
					fmt.Sprintf("Template registry path for tool_name %q escapes templates/backlog/registries: %v", toolName, terr),
					[]string{".gsd/backlog-registry.yaml", tmplRel},
					"Use a valid tool_name matching templates/backlog/registries/<tool_name>.registry.yaml.",
				))
			} else if found {
				var tmplReg map[string]any
				if yerr := yaml.Unmarshal(tmplData, &tmplReg); yerr != nil {
					findings = append(findings, parFinding(
						fmt.Sprintf("Malformed template registry %s: %v", tmplRel, yerr),
						[]string{tmplRel},
						"Fix YAML syntax in the template backlog registry.",
					))
				} else {
					findings = append(findings, compareBacklogRegistries(reg, tmplReg, tmplRel)...)
				}
			}
		}
	}
	return findings
}

func compareBacklogRegistries(installed, tmpl map[string]any, tmplRel string) []detectors.DetectorFinding {
	instOps, _ := installed["operations"].(map[string]any)
	tmplOps, _ := tmpl["operations"].(map[string]any)
	allKeysMap := make(map[string]bool, len(instOps)+len(tmplOps))
	for k := range instOps {
		allKeysMap[k] = true
	}
	for k := range tmplOps {
		allKeysMap[k] = true
	}
	allKeys := make([]string, 0, len(allKeysMap))
	for k := range allKeysMap {
		allKeys = append(allKeys, k)
	}
	sort.Strings(allKeys)

	var findings []detectors.DetectorFinding
	for _, k := range allKeys {
		ioRaw, inInst := instOps[k]
		toRaw, inTmpl := tmplOps[k]
		if !inInst {
			findings = append(findings, parFinding(
				fmt.Sprintf("Backlog registry .gsd/backlog-registry.yaml omits template operation %q", k),
				[]string{".gsd/backlog-registry.yaml", tmplRel},
				fmt.Sprintf("Sync operation %q from %s to .gsd/backlog-registry.yaml.", k, tmplRel),
			))
			continue
		}
		if !inTmpl {
			findings = append(findings, parFinding(
				fmt.Sprintf("Backlog registry .gsd/backlog-registry.yaml declares extra operation %q absent from %s", k, tmplRel),
				[]string{".gsd/backlog-registry.yaml", tmplRel},
				fmt.Sprintf("Sync operation %q between .gsd/backlog-registry.yaml and %s.", k, tmplRel),
			))
			continue
		}
		io, _ := ioRaw.(map[string]any)
		to, _ := toRaw.(map[string]any)
		imcp, _ := io["mcp_tool"].(string)
		tmcp, _ := to["mcp_tool"].(string)
		if imcp != tmcp {
			findings = append(findings, parFinding(
				fmt.Sprintf("Backlog registry operation %q mcp_tool %q differs from template %q", k, imcp, tmcp),
				[]string{".gsd/backlog-registry.yaml", tmplRel},
				fmt.Sprintf("Align operations.%s.mcp_tool between .gsd/backlog-registry.yaml and %s.", k, tmplRel),
			))
		}
		if !reflect.DeepEqual(io["params"], to["params"]) {
			findings = append(findings, parFinding(
				fmt.Sprintf("Backlog registry operation %q params differ from template %s", k, tmplRel),
				[]string{".gsd/backlog-registry.yaml", tmplRel},
				fmt.Sprintf("Align operations.%s.params between .gsd/backlog-registry.yaml and %s.", k, tmplRel),
			))
		}
	}
	return findings
}

// Entry returns the DetectorEntry for PAR-01.
func Entry() detectors.DetectorEntry {
	return detectors.DetectorEntry{
		DetectorID:  DetectorID,
		Domain:      Domain,
		Version:     Version,
		Description: Description,
		Category:    Category,
		TargetGlobs: append([]string(nil), TargetGlobs...),
		Fn:          Detect,
	}
}

// Register registers PAR-01 in reg, creating a registry when reg is nil.
func Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error) {
	if reg == nil {
		reg = detectors.NewDetectorRegistry()
	}
	if _, ok := reg.Get(DetectorID); !ok {
		if err := reg.Register(Entry()); err != nil {
			return nil, err
		}
	}
	return reg, nil
}
