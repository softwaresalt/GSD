package verifyworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

func TestVerifyWorkspaceOnRepository(t *testing.T) {
	home := version.Home()
	staging := t.TempDir()
	report, err := VerifyWorkspace(home, home, staging)
	if err != nil {
		t.Fatalf("VerifyWorkspace failed: %v", err)
	}
	if report.Status != "PASS" {
		t.Fatalf("expected VerifyWorkspace status PASS on repository, got %s (blockers=%v, strict=%v, unresolved=%v, checks=%v)",
			report.Status,
			report.Raw["blockers"],
			report.Raw["strict_schema_blockers"],
			report.Raw["unresolved"],
			report.Raw["targeted_checks"],
		)
	}
	rend, _ := report.Raw["rendered"].([]map[string]any)
	skip, _ := report.Raw["skipped"].([]map[string]any)
	if len(rend) < 64 || len(skip) != 12 || len(rend)+len(skip) != len(manifestArtifacts(t, home)) {
		t.Fatalf("expected >=64 rendered, 12 skipped, and rendered+skipped == manifest artifacts, got rendered=%d, skipped=%d", len(rend), len(skip))
	}
}

func manifestArtifacts(t *testing.T, home string) []any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	arts, _ := m["artifacts"].([]any)
	return arts
}

func TestSupportedCapabilityPacksMatchRegistry(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRootRel, "templates", "packs", "capability-pack-registry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var reg struct {
		Packs []struct {
			ID string `yaml:"id"`
		} `yaml:"packs"`
	}
	if err := yaml.Unmarshal(raw, &reg); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, p := range reg.Packs {
		ids[p.ID] = true
		if !IsSupportedCapabilityPack(p.ID) {
			t.Errorf("registry pack %q missing from SupportedCapabilityPacks", p.ID)
		}
	}
	if len(ids) != 3 || len(SupportedCapabilityPacks) != 3 {
		t.Fatalf("expected exactly 3 packs, registry=%v supported=%v", ids, SupportedCapabilityPacks)
	}
	for _, want := range []string{"agent-engram", "backlogit", "graphtor-docs"} {
		if !ids[want] || !SupportedCapabilityPacks[want] {
			t.Errorf("missing %s", want)
		}
	}
	for p := range schemacontracts.FoldedCoreCapabilityPacks {
		if SupportedCapabilityPacks[p] || ids[p] {
			t.Errorf("folded pack %q must not be a supported or registry pack", p)
		}
	}
}

func TestFoldedCorePackDelegation(t *testing.T) {
	if len(schemacontracts.FoldedCoreCapabilityPacks) != 5 || len(FoldedCorePacks) != 5 {
		t.Fatalf("expected 5 folded packs, got %d/%d", len(schemacontracts.FoldedCoreCapabilityPacks), len(FoldedCorePacks))
	}
	for p := range schemacontracts.FoldedCoreCapabilityPacks {
		if !IsFoldedCorePack(p) {
			t.Errorf("IsFoldedCorePack(%q) = false", p)
		}
	}
	if IsFoldedCorePack("backlogit") {
		t.Error("backlogit is not folded")
	}
}

func TestDeriveTemplateVariablesMultiRootSourceGlob(t *testing.T) {
	manifest := map[string]any{"variables_used": map[string]any{"SOURCE_DIR": "internal"}}
	langs := map[string]any{"primary": "Go"}
	cases := []struct {
		name      string
		structure map[string]any
		want      string
	}{
		{"source_dirs", map[string]any{"source_dirs": []any{"cmd/gsd", "internal"}}, "{cmd/gsd,internal}/**/*.go"},
		{"source_layout", map[string]any{"source_layout": "cmd/gsd, internal/"}, "{cmd/gsd,internal}/**/*.go"},
		{"single", map[string]any{"source_layout": "internal"}, "internal/**/*.go"},
		{"none", nil, "internal/**/*.go"},
	}
	for _, c := range cases {
		profile := map[string]any{"languages": langs}
		if c.structure != nil {
			profile["structure"] = c.structure
		}
		vars := deriveTemplateVariables(t.TempDir(), manifest, map[string]any{}, profile, map[string]any{}, false)
		if got := vars["SOURCE_GLOB"]; got != c.want {
			t.Errorf("%s: SOURCE_GLOB = %q, want %q", c.name, got, c.want)
		}
		if vars["FILE_EXT"] != "go" {
			t.Errorf("%s: FILE_EXT = %q", c.name, vars["FILE_EXT"])
		}
	}
}

func TestDeriveTemplateVariablesCoreDefaults(t *testing.T) {
	vars := deriveTemplateVariables(t.TempDir(), map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, false)
	for k, want := range map[string]string{
		"ALT_DOC_REVIEW_PROVIDER": "none",
		"ALT_DOC_REVIEW_FAMILY":   "none",
		"ALT_REVIEW_PROVIDER":     "none",
		"ALT_REVIEW_FAMILY":       "none",
		"HARNESS_MANIFEST_PATH":   ".gsd/harness-manifest.yaml",
		"DOCS_SECURITY":           "docs/security",
		"AGENTIC_CONFIG_GLOB":     ".github/**,.vscode/**",
	} {
		if vars[k] != want {
			t.Errorf("%s = %q, want %q", k, vars[k], want)
		}
	}
	for _, k := range []string{"FORMAT_FIX_COMMAND", "GSD_VERSION", "FILE_EXT", "SOURCE_GLOB", "SECURITY_CONFIG_RULES", "SECURITY_OWASP_PATTERNS"} {
		if _, ok := vars[k]; !ok {
			t.Errorf("%s not bound", k)
		}
	}
	for _, k := range []string{"SECURITY_CONFIG_RULES", "SECURITY_OWASP_PATTERNS"} {
		if v := vars[k]; v == "" || strings.ContainsAny(v, "`|\n") {
			t.Errorf("%s must be single-line, backtick-free, pipe-free: %q", k, v)
		}
	}
}
