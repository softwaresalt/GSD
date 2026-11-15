// Package par implements PAR-* cross-surface golden parity detectors, starting with PAR-01.
package par

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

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
	parPlaceholderRe       = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)
	canonicalMCPTools      = []string{"checkpoint_scan", "review_record-result", "review_recover-recording"}
	parTriggerPrefixes     = []string{".gsd/", "templates/", ".github/", "internal/ops/", "internal/backlogsuf/", "internal/cli/", "internal/checkpoint/"}
	parTriggerExactPath    = ".mcp.json"
	projectionAllowlistFunc = func() []string { return ops.DefaultRegistry().ProjectionAllowlist() }
	_                      = bundle.Open
	_                      = version.Version
)

type parManifest struct {
	Artifacts []parManifestArtifact `yaml:"artifacts"`
}

type parManifestArtifact struct {
	Path     string `yaml:"path"`
	Template string `yaml:"template"`
}

// par01ResolveTemplateRoot resolves an external template/registry bundle or directory when templates/ is absent from ctx.WorkspaceRoot.
func par01ResolveTemplateRoot(ctx detectors.DetectorContext) (*bundle.Bundle, string, []detectors.DetectorFinding, error) {
	return nil, "", nil, errors.New("234.001-T:TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity")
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
	var findings []detectors.DetectorFinding
	if tmplDir, terr := ops.ResolveContainedPath(root, "templates"); terr != nil || func() bool { info, serr := os.Stat(tmplDir); return serr != nil || !info.IsDir() }() {
		b, dir, resFindings, rerr := par01ResolveTemplateRoot(ctx)
		if b != nil {
			defer func() { _ = b.Close() }()
		}
		_ = dir
		findings = append(findings, resFindings...)
		if rerr != nil {
			findings = append(findings, parFinding(rerr.Error(), []string{".gsd/harness-manifest.yaml"}, "Resolve external bundle source."))
		}
	}
	findings = append(findings, checkManifestParity(root)...)
	findings = append(findings, checkMCPParity(root)...)
	findings = append(findings, checkBacklogRegistryParity(root)...)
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

func checkManifestParity(root string) []detectors.DetectorFinding {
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

	hasTemplatesDir := false
	templatesRoot := ""
	if tmplDir, terr := ops.ResolveContainedPath(root, "templates"); terr == nil {
		if info, serr := os.Stat(tmplDir); serr == nil && info.IsDir() {
			hasTemplatesDir = true
			templatesRoot = tmplDir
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
		if hasTemplatesDir && strings.HasSuffix(tmpl, ".tmpl") {
			tmplSub := strings.TrimPrefix(filepath.ToSlash(tmpl), "templates/")
			tmplRel := "templates/" + tmplSub
			resolvedTmpl, terr := ops.ResolveContainedPath(templatesRoot, tmplSub)
			if terr != nil {
				findings = append(findings, parFinding(
					fmt.Sprintf("Manifest template %q for %q escapes templates/: %v", tmpl, artPath, terr),
					[]string{tmplRel, artPath, ".gsd/harness-manifest.yaml"},
					"Ensure template paths in .gsd/harness-manifest.yaml resolve inside templates/.",
				))
				continue
			}
			if info, serr := os.Stat(resolvedTmpl); serr != nil || !info.Mode().IsRegular() {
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

	expected := projectionAllowlistFunc()
	if len(expected) == 0 {
		expected = append([]string(nil), canonicalMCPTools...)
	}
	expectedSet := make(map[string]bool, len(expected))
	for _, t := range expected {
		expectedSet[t] = true
	}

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

func checkBacklogRegistryParity(root string) []detectors.DetectorFinding {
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
		registriesDir, regDirErr := ops.ResolveContainedPath(root, "templates/backlog/registries")
		tmplRel := "templates/backlog/registries/" + toolName + ".registry.yaml"
		if regDirErr == nil {
			tmplPath, terr := ops.ResolveContainedPath(registriesDir, toolName+".registry.yaml")
			if terr != nil {
				findings = append(findings, parFinding(
					fmt.Sprintf("Template registry path for tool_name %q escapes templates/backlog/registries: %v", toolName, terr),
					[]string{".gsd/backlog-registry.yaml", tmplRel},
					"Use a valid tool_name matching templates/backlog/registries/<tool_name>.registry.yaml.",
				))
			} else if tmplData, rerr := os.ReadFile(tmplPath); rerr == nil {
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
